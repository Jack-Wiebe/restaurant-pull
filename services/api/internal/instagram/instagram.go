// Package instagram normalizes public Instagram post/reel URLs and fetches
// captions from the public embed page as a best-effort local feature.
package instagram

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/cache"
)

// ErrUnsupportedURL indicates the input is not a public Instagram post, reel, or profile URL.
var ErrUnsupportedURL = errors.New("unsupported Instagram URL")

// PostContent is the public caption and author handle extracted from an
// Instagram post/reel embed page.
type PostContent struct {
	Caption      string
	AuthorHandle string
}

// FetchError describes a failed caption fetch from the Instagram embed page.
type FetchError struct {
	Reason string
	Err    error
}

func (e *FetchError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("caption fetch failed: %s: %v", e.Reason, e.Err)
	}
	return "caption fetch failed: " + e.Reason
}

func (e *FetchError) Unwrap() error { return e.Err }

// ParsedURL is a normalized public Instagram post, reel, or profile URL.
type ParsedURL struct {
	CanonicalURL string
	EmbedPath    string
	Kind         string
	Shortcode    string
	Handle       string
}

var shortcodePattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// ParseURL validates an Instagram post, reel, or profile URL and returns its
// canonical form plus embed path (post/reel) or handle (profile).
func ParseURL(raw string) (ParsedURL, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ParsedURL{}, fmt.Errorf("%w: URL is empty", ErrUnsupportedURL)
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return ParsedURL{}, fmt.Errorf("%w: enter a full Instagram post, reel, or profile URL", ErrUnsupportedURL)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return ParsedURL{}, fmt.Errorf("%w: URL must use http or https", ErrUnsupportedURL)
	}

	host := strings.ToLower(parsed.Hostname())
	switch host {
	case "instagram.com", "www.instagram.com", "m.instagram.com":
	default:
		return ParsedURL{}, fmt.Errorf("%w: only instagram.com post, reel, or profile URLs are supported", ErrUnsupportedURL)
	}

	parts := make([]string, 0, 3)
	for _, segment := range strings.Split(parsed.Path, "/") {
		if segment != "" {
			parts = append(parts, segment)
		}
	}
	if len(parts) == 1 {
		handle, err := normalizeHandle(parts[0])
		if err != nil {
			return ParsedURL{}, fmt.Errorf("%w: expected an Instagram profile handle", ErrUnsupportedURL)
		}
		return ParsedURL{
			CanonicalURL: fmt.Sprintf("https://www.instagram.com/%s/", handle),
			Kind:         "profile",
			Handle:       handle,
		}, nil
	}
	if len(parts) != 2 {
		return ParsedURL{}, fmt.Errorf("%w: expected an Instagram post, reel, or profile URL", ErrUnsupportedURL)
	}

	kind := strings.ToLower(parts[0])
	switch kind {
	case "p":
		kind = "p"
	case "reel", "reels":
		kind = "reel"
	default:
		return ParsedURL{}, fmt.Errorf("%w: only post (/p/), reel (/reel/), and profile URLs are supported", ErrUnsupportedURL)
	}

	shortcode := parts[1]
	if !shortcodePattern.MatchString(shortcode) {
		return ParsedURL{}, fmt.Errorf("%w: invalid post shortcode", ErrUnsupportedURL)
	}

	return ParsedURL{
		CanonicalURL: fmt.Sprintf("https://www.instagram.com/%s/%s/", kind, shortcode),
		EmbedPath:    fmt.Sprintf("/%s/%s/embed/captioned/", kind, shortcode),
		Kind:         kind,
		Shortcode:    shortcode,
	}, nil
}

// EmbedFetcher fetches captions from Instagram's public embed page.
type EmbedFetcher struct {
	BaseURL    string
	UserAgent  string
	HTTPClient *http.Client
	MaxBytes   int64
	cache      *cache.Cache[string, PostContent]
}

// NewEmbedFetcher creates a fetcher with conservative local defaults.
func NewEmbedFetcher(userAgent string) *EmbedFetcher {
	if strings.TrimSpace(userAgent) == "" {
		userAgent = "restaurant-pull-local-test-bench/0.1"
	}
	return &EmbedFetcher{
		BaseURL:    "https://www.instagram.com",
		UserAgent:  userAgent,
		HTTPClient: &http.Client{Timeout: 10 * time.Second},
		MaxBytes:   2 << 20,
		cache:      cache.New[string, PostContent](128, 10*time.Minute),
	}
}

// ClearCache clears cached post metadata.
func (f *EmbedFetcher) ClearCache() {
	if f != nil {
		f.cache.Clear()
	}
}

// FetchCaption fetches and parses the caption for a public Instagram post/reel URL.
func (f *EmbedFetcher) FetchCaption(ctx context.Context, rawURL string) (string, error) {
	content, err := f.FetchPost(ctx, rawURL)
	if err != nil {
		return "", err
	}
	return content.Caption, nil
}

// FetchPost fetches the public caption and author handle for a post/reel URL.
func (f *EmbedFetcher) FetchPost(ctx context.Context, rawURL string) (PostContent, error) {
	parsed, err := ParseURL(rawURL)
	if err != nil {
		return PostContent{}, err
	}
	if parsed.Kind == "profile" {
		return PostContent{}, &FetchError{Reason: "profile URLs do not have a caption"}
	}
	cacheKey := parsed.CanonicalURL
	if cached, ok := f.cache.Get(cacheKey); ok {
		return cached, nil
	}

	baseURL := strings.TrimRight(f.BaseURL, "/")
	if baseURL == "" {
		baseURL = "https://www.instagram.com"
	}
	client := f.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	maxBytes := f.MaxBytes
	if maxBytes <= 0 {
		maxBytes = 2 << 20
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+parsed.EmbedPath, nil)
	if err != nil {
		return PostContent{}, &FetchError{Reason: "could not build embed request", Err: err}
	}
	userAgent := strings.TrimSpace(f.UserAgent)
	if userAgent == "" {
		userAgent = "restaurant-pull-local-test-bench/0.1"
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml")

	resp, err := client.Do(req)
	if err != nil {
		return PostContent{}, &FetchError{Reason: "network error", Err: err}
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return PostContent{}, &FetchError{Reason: fmt.Sprintf("Instagram returned HTTP %d", resp.StatusCode)}
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return PostContent{}, &FetchError{Reason: "could not read response", Err: err}
	}
	if int64(len(body)) > maxBytes {
		return PostContent{}, &FetchError{Reason: "response exceeded size limit"}
	}

	content, err := ParsePostHTML(body)
	if err != nil {
		return PostContent{}, &FetchError{Reason: err.Error()}
	}
	f.cache.Set(cacheKey, content)
	return content, nil
}

// ParsePostHTML extracts the caption and public author handle from an embed page.
func ParsePostHTML(data []byte) (PostContent, error) {
	caption, err := ParseCaptionHTML(data)
	if err != nil {
		return PostContent{}, err
	}
	return PostContent{Caption: caption, AuthorHandle: parsePostAuthorHandle(data)}, nil
}

var (
	postAuthorHTMLPattern = regexp.MustCompile(`(?is)class="[^"]*UsernameText[^"]*"[^>]*>\s*([^<]+?)\s*<`)
	postAuthorJSONPattern = regexp.MustCompile(`\\?"username\\?"\s*:\s*\\?"([A-Za-z0-9._]{1,30})\\?"`)
	postAuthorURLPattern  = regexp.MustCompile(`(?i)href="https?://(?:www\.)?instagram\.com/([A-Za-z0-9._]{1,30})/\?[^"]*utm_source=ig_embed[^"]*"[^>]*class="[^"]*Username`)
)

func parsePostAuthorHandle(data []byte) string {
	raw := string(data)
	candidates := []string{}
	if match := postAuthorHTMLPattern.FindStringSubmatch(raw); len(match) > 1 {
		candidates = append(candidates, html.UnescapeString(match[1]))
	}
	if match := postAuthorJSONPattern.FindStringSubmatch(raw); len(match) > 1 {
		candidates = append(candidates, match[1])
	}
	if match := postAuthorURLPattern.FindStringSubmatch(raw); len(match) > 1 {
		candidates = append(candidates, match[1])
	}
	for _, candidate := range candidates {
		if handle, err := normalizeHandle(candidate); err == nil {
			return handle
		}
	}
	return ""
}

// ParseCaptionHTML extracts the caption text from an Instagram embed page.
func ParseCaptionHTML(html []byte) (string, error) {
	raw := string(html)
	chunk := ""
	if idx := strings.Index(raw, `\"edge_media_to_caption\"`); idx >= 0 {
		chunk = unescapeJSLayer(raw[idx:])
	} else if idx := strings.Index(raw, `"edge_media_to_caption"`); idx >= 0 {
		chunk = raw[idx:]
	} else {
		return "", errors.New("caption not found in embed page")
	}

	textKey := `"text"`
	keyIdx := strings.Index(chunk, textKey)
	if keyIdx < 0 {
		return "", errors.New("caption text field not found in embed page")
	}
	colonIdx := strings.IndexByte(chunk[keyIdx+len(textKey):], ':')
	if colonIdx < 0 {
		return "", errors.New("malformed caption field")
	}
	i := keyIdx + len(textKey) + colonIdx + 1
	for i < len(chunk) && (chunk[i] == ' ' || chunk[i] == '\t' || chunk[i] == '\r' || chunk[i] == '\n') {
		i++
	}
	if i >= len(chunk) || chunk[i] != '"' {
		return "", errors.New("caption text is not a string")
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
	if i > len(chunk) || chunk[i-1] != '"' || i-1 == start {
		return "", errors.New("unterminated caption string")
	}

	var caption string
	if err := json.Unmarshal([]byte(chunk[start:i]), &caption); err != nil {
		return "", fmt.Errorf("could not decode caption: %w", err)
	}
	caption = strings.TrimSpace(caption)
	if caption == "" {
		return "", errors.New("caption is empty")
	}
	return caption, nil
}

// unescapeJSLayer collapses one round of JS/JSON string escaping so the
// embedded caption JSON becomes directly parseable.
func unescapeJSLayer(input string) string {
	var builder strings.Builder
	builder.Grow(len(input))
	for i := 0; i < len(input); i++ {
		if input[i] != '\\' || i+1 >= len(input) {
			builder.WriteByte(input[i])
			continue
		}
		next := input[i+1]
		switch next {
		case '\\', '"', '/':
			builder.WriteByte(next)
			i++
		default:
			builder.WriteByte('\\')
		}
	}
	return builder.String()
}
