package instagram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/cache"
	"golang.org/x/net/html"
)

var (
	handlePattern    = regexp.MustCompile(`^[A-Za-z0-9._]{1,30}$`)
	mentionRegexp    = regexp.MustCompile(`(?:^|[^\w.])@([A-Za-z0-9._]{1,30})`)
	profileURLRegexp = regexp.MustCompile(`(?i)(?:https?://)?(?:www\.)?instagram\.com/([A-Za-z0-9._]{1,30})/?`)
)

var reservedInstagramPaths = map[string]bool{
	"p": true, "reel": true, "reels": true, "stories": true, "explore": true,
	"direct": true, "tv": true, "accounts": true, "about": true, "developer": true,
	"legal": true, "privacy": true, "terms": true, "emails": true, "web": true,
}

// Profile is the anonymously observable public profile information used by
// the linked-profile resolution tiers.
type Profile struct {
	Handle          string
	FullName        string
	PageTitle       string
	Bio             string
	MetaDescription string
	WebsiteLinks    []string
	PostCaptions    []string
}

// ProfileFetchError describes a failed anonymous profile fetch.
type ProfileFetchError struct {
	Handle string
	Reason string
	Err    error
}

func (e *ProfileFetchError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("profile %s fetch failed: %s: %v", e.Handle, e.Reason, e.Err)
	}
	return fmt.Sprintf("profile %s fetch failed: %s", e.Handle, e.Reason)
}

func (e *ProfileFetchError) Unwrap() error { return e.Err }

// ExtractProfileHandles finds @handle mentions and Instagram profile URLs in text.
func ExtractProfileHandles(text string) []string {
	seen := make(map[string]bool)
	handles := make([]string, 0, 2)
	add := func(raw string) {
		handle := strings.ToLower(strings.TrimRight(strings.TrimSpace(raw), "."))
		if !handlePattern.MatchString(handle) || reservedInstagramPaths[handle] {
			return
		}
		if strings.HasPrefix(handle, ".") || strings.HasSuffix(handle, ".") || strings.Contains(handle, "..") {
			return
		}
		if seen[handle] {
			return
		}
		seen[handle] = true
		handles = append(handles, handle)
	}

	for _, match := range mentionRegexp.FindAllStringSubmatch(text, -1) {
		add(match[1])
	}
	for _, match := range profileURLRegexp.FindAllStringSubmatch(text, -1) {
		add(match[1])
	}
	return handles
}

func normalizeHandle(raw string) (string, error) {
	handle := strings.ToLower(strings.TrimSpace(raw))
	handle = strings.TrimPrefix(handle, "@")
	handle = strings.TrimRight(handle, "/")
	if !handlePattern.MatchString(handle) || reservedInstagramPaths[handle] ||
		strings.HasPrefix(handle, ".") || strings.HasSuffix(handle, ".") || strings.Contains(handle, "..") {
		return "", fmt.Errorf("invalid Instagram handle %q", raw)
	}
	return handle, nil
}

// ProfileClient fetches public profile pages and profile embed pages anonymously.
type ProfileClient struct {
	BaseURL    string
	UserAgent  string
	HTTPClient *http.Client
	MaxBytes   int64
	cache      *cache.Cache[string, Profile]
}

// NewProfileClient creates a profile client with local conservative defaults.
func NewProfileClient(userAgent string) *ProfileClient {
	if strings.TrimSpace(userAgent) == "" {
		userAgent = "restaurant-pull-local-test-bench/0.1"
	}
	return &ProfileClient{
		BaseURL:    "https://www.instagram.com",
		UserAgent:  userAgent,
		HTTPClient: &http.Client{Timeout: 10 * time.Second},
		MaxBytes:   2 << 20,
		cache:      cache.New[string, Profile](256, 10*time.Minute),
	}
}

// ClearCache clears cached public profile data.
func (c *ProfileClient) ClearCache() {
	if c != nil {
		c.cache.Clear()
	}
}

func (c *ProfileClient) fetch(ctx context.Context, path string) ([]byte, error) {
	baseURL := strings.TrimRight(c.BaseURL, "/")
	if baseURL == "" {
		baseURL = "https://www.instagram.com"
	}
	client := c.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	maxBytes := c.MaxBytes
	if maxBytes <= 0 {
		maxBytes = 2 << 20
	}
	userAgent := strings.TrimSpace(c.UserAgent)
	if userAgent == "" {
		userAgent = "restaurant-pull-local-test-bench/0.1"
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > maxBytes {
		return nil, errors.New("response exceeded size limit")
	}
	return body, nil
}

// FetchProfile fetches the public profile page and profile embed page. A
// failure of one page is tolerated as long as the other succeeds.
func (c *ProfileClient) FetchProfile(ctx context.Context, rawHandle string) (Profile, error) {
	handle, err := normalizeHandle(rawHandle)
	if err != nil {
		return Profile{}, &ProfileFetchError{Handle: rawHandle, Reason: "invalid handle", Err: err}
	}
	if cached, ok := c.cache.Get(handle); ok {
		return cloneProfile(cached), nil
	}

	var pageData, embedData []byte
	var pageErr, embedErr error
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		pageData, pageErr = c.fetch(ctx, "/"+handle+"/")
	}()
	go func() {
		defer wg.Done()
		embedData, embedErr = c.fetch(ctx, "/"+handle+"/embed/")
	}()
	wg.Wait()
	if pageErr != nil && embedErr != nil {
		return Profile{}, &ProfileFetchError{
			Handle: handle,
			Reason: "profile page and embed page unavailable",
			Err:    errors.Join(pageErr, embedErr),
		}
	}

	profile := Profile{Handle: handle}
	if pageErr == nil {
		pageProfile := ParseProfilePageHTML(pageData, handle)
		mergeProfile(&profile, pageProfile)
	}
	if embedErr == nil {
		embedProfile := ParseProfileEmbedHTML(embedData, handle)
		mergeProfile(&profile, embedProfile)
	}
	c.cache.Set(handle, cloneProfile(profile))
	return profile, nil
}

func cloneProfile(profile Profile) Profile {
	profile.WebsiteLinks = append([]string{}, profile.WebsiteLinks...)
	profile.PostCaptions = append([]string{}, profile.PostCaptions...)
	return profile
}

func mergeProfile(dst *Profile, src Profile) {
	if dst.FullName == "" {
		dst.FullName = src.FullName
	}
	if dst.PageTitle == "" {
		dst.PageTitle = src.PageTitle
	}
	if dst.Bio == "" {
		dst.Bio = src.Bio
	}
	if dst.MetaDescription == "" {
		dst.MetaDescription = src.MetaDescription
	}
	dst.WebsiteLinks = appendUniqueStrings(dst.WebsiteLinks, src.WebsiteLinks...)
	dst.PostCaptions = appendUniqueStrings(dst.PostCaptions, src.PostCaptions...)
}

func appendUniqueStrings(existing []string, values ...string) []string {
	seen := make(map[string]bool, len(existing))
	for _, item := range existing {
		seen[item] = true
	}
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		existing = append(existing, value)
	}
	return existing
}

// ParseProfilePageHTML parses public profile page HTML for display name,
// metadata, public bio text, and website links.
func ParseProfilePageHTML(data []byte, handle string) Profile {
	profile := Profile{Handle: strings.ToLower(handle)}
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return profile
	}

	var walk func(*html.Node, bool)
	walk = func(node *html.Node, inHead bool) {
		if node.Type == html.ElementNode {
			if node.Data == "head" {
				inHead = true
			}
			switch node.Data {
			case "title":
				if inHead && profile.PageTitle == "" {
					profile.PageTitle = strings.TrimSpace(nodeText(node))
					if profile.FullName == "" {
						profile.FullName = displayNameFromTitle(profile.PageTitle, handle)
					}
				}
			case "meta":
				if inHead {
					property := attrValue(node, "property")
					name := attrValue(node, "name")
					content := attrValue(node, "content")
					switch {
					case property == "og:title" || name == "og:title" || name == "twitter:title":
						if content != "" && profile.FullName == "" {
							profile.PageTitle = firstNonEmpty(profile.PageTitle, htmlUnescape(content))
							profile.FullName = displayNameFromTitle(htmlUnescape(content), handle)
						}
					case property == "og:description" || name == "description":
						if content != "" && profile.MetaDescription == "" {
							profile.MetaDescription = htmlUnescape(content)
						}
					}
				}
			}

			class := attrValue(node, "class")
			if containsClass(class, "_ap3a") {
				bioText := strings.TrimSpace(nodeText(node))
				if bioText != "" && profile.Bio == "" {
					profile.Bio = bioText
				}
				collectAnchors(node, &profile.WebsiteLinks)
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child, inHead)
		}
	}
	walk(doc, false)

	if profile.FullName == "" && profile.PageTitle != "" {
		profile.FullName = displayNameFromTitle(profile.PageTitle, handle)
	}
	return profile
}

func collectAnchors(node *html.Node, links *[]string) {
	if node.Type == html.ElementNode && node.Data == "a" {
		href := attrValue(node, "href")
		if href != "" && isExternalWebsiteURL(href) {
			*links = appendUniqueStrings(*links, href)
		}
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		collectAnchors(child, links)
	}
}

func isExternalWebsiteURL(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		return false
	}
	return !strings.Contains(lower, "instagram.com/") && !strings.Contains(lower, "facebook.com/") &&
		!strings.Contains(lower, "threads.net/") && !strings.Contains(lower, "cdninstagram.com/") &&
		!strings.Contains(lower, "fbcdn.net/")
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func attrValue(node *html.Node, name string) string {
	for _, attr := range node.Attr {
		if strings.EqualFold(attr.Key, name) {
			return attr.Val
		}
	}
	return ""
}

func containsClass(classList, wanted string) bool {
	for _, class := range strings.Fields(classList) {
		if class == wanted {
			return true
		}
	}
	return false
}

func nodeText(node *html.Node) string {
	var builder strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "script", "style", "noscript":
				return
			case "br":
				builder.WriteByte('\n')
				return
			}
		}
		if n.Type == html.TextNode {
			builder.WriteString(n.Data)
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(node)
	text := htmlUnescape(builder.String())
	lines := strings.Split(text, "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func htmlUnescape(value string) string {
	return html.UnescapeString(value)
}

func displayNameFromTitle(title, handle string) string {
	title = strings.TrimSpace(htmlUnescape(title))
	if title == "" || strings.EqualFold(title, "Instagram") {
		return ""
	}
	lower := strings.ToLower(title)
	handleMarker := "(@" + strings.ToLower(handle) + ")"
	if idx := strings.Index(lower, handleMarker); idx >= 0 {
		title = strings.TrimSpace(title[:idx])
	}
	if strings.Contains(title, "•") {
		title = strings.TrimSpace(strings.SplitN(title, "•", 2)[0])
	}
	if strings.EqualFold(title, "Instagram") || strings.EqualFold(title, handle) {
		return ""
	}
	return strings.TrimSpace(title)
}

// ParseProfileEmbedHTML parses the anonymous profile embed page for profile
// identity and recent post captions.
func ParseProfileEmbedHTML(data []byte, handle string) Profile {
	profile := Profile{Handle: strings.ToLower(handle)}
	raw := string(data)
	profile.PostCaptions = ParseAllCaptionsHTML(data)
	if strings.Contains(raw, `\"full_name\"`) || strings.Contains(raw, `\"edge_media_to_caption\"`) {
		raw = unescapeJSLayer(raw)
	}
	if fullName, err := extractJSONStringAfterKey(raw, "full_name"); err == nil {
		profile.FullName = strings.TrimSpace(fullName)
	}
	return profile
}

// ParseAllCaptionsHTML extracts every caption text found in an embed page.
func ParseAllCaptionsHTML(data []byte) []string {
	raw := string(data)
	if strings.Contains(raw, `\"edge_media_to_caption\"`) {
		raw = unescapeJSLayer(raw)
	}
	const marker = `"edge_media_to_caption"`
	captions := make([]string, 0, 4)
	seen := make(map[string]bool)
	offset := 0
	for {
		rel := strings.Index(raw[offset:], marker)
		if rel < 0 {
			break
		}
		start := offset + rel
		if text, err := extractCaptionTextFromChunk(raw[start:]); err == nil {
			text = strings.TrimSpace(text)
			if text != "" && !seen[text] {
				seen[text] = true
				captions = append(captions, text)
			}
		}
		offset = start + len(marker)
	}
	return captions
}

func extractCaptionTextFromChunk(chunk string) (string, error) {
	value, err := extractJSONStringAfterKey(chunk, "text")
	if err != nil {
		return "", err
	}
	return value, nil
}

func extractJSONStringAfterKey(chunk, key string) (string, error) {
	keyToken := `"` + key + `"`
	keyIdx := strings.Index(chunk, keyToken)
	if keyIdx < 0 {
		return "", fmt.Errorf("key %q not found", key)
	}
	i := keyIdx + len(keyToken)
	for i < len(chunk) && (chunk[i] == ' ' || chunk[i] == '\t' || chunk[i] == '\r' || chunk[i] == '\n') {
		i++
	}
	if i >= len(chunk) || chunk[i] != ':' {
		return "", fmt.Errorf("malformed value for %q", key)
	}
	i++
	for i < len(chunk) && (chunk[i] == ' ' || chunk[i] == '\t' || chunk[i] == '\r' || chunk[i] == '\n') {
		i++
	}
	if i >= len(chunk) || chunk[i] != '"' {
		return "", fmt.Errorf("value for %q is not a string", key)
	}

	start := i
	i++
	for i < len(chunk) {
		if chunk[i] == '\\' {
			i += 2
			continue
		}
		if chunk[i] == '"' {
			i++
			break
		}
		i++
	}
	if i > len(chunk) || i-1 == start || chunk[i-1] != '"' {
		return "", fmt.Errorf("unterminated string for %q", key)
	}
	var value string
	if err := json.Unmarshal([]byte(chunk[start:i]), &value); err != nil {
		return "", fmt.Errorf("could not decode %q: %w", key, err)
	}
	return value, nil
}
