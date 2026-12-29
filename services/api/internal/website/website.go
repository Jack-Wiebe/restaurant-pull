// Package website extracts external links and safely fetches website pages for
// address/name clues in the linked-profile fallback pipeline.
package website

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/cache"
	"golang.org/x/net/html"
)

var linkRegexp = regexp.MustCompile(`(?i)https?://[^\s<>"'\])]+`)

var blockedHosts = []string{
	"instagram.com", "facebook.com", "threads.net", "tiktok.com",
	"twitter.com", "x.com", "youtube.com", "youtu.be", "pinterest.com",
	"snapchat.com", "linkedin.com", "cdninstagram.com", "fbcdn.net",
}

// StructuredPlace is a restaurant name/address extracted from structured data.
type StructuredPlace struct {
	Name    string
	Address string
}

// Page is the parsed relevant content of an externally fetched website.
type Page struct {
	URL         string
	Title       string
	Description string
	Text        string
	Links       []string
	Places      []StructuredPlace
}

// ExtractLinks returns unique external website links, excluding common social
// media/CDN hosts and Instagram links.
func ExtractLinks(text string) []string {
	seen := make(map[string]bool)
	links := make([]string, 0, 2)
	for _, raw := range linkRegexp.FindAllString(text, -1) {
		candidate := strings.TrimRight(raw, ".,;:!?)]}")
		parsed, err := url.Parse(candidate)
		if err != nil || parsed.Hostname() == "" {
			continue
		}
		if isBlockedHost(parsed.Hostname()) {
			continue
		}
		if seen[candidate] {
			continue
		}
		seen[candidate] = true
		links = append(links, candidate)
	}
	return links
}

func isBlockedHost(host string) bool {
	lower := strings.ToLower(strings.TrimSuffix(host, "."))
	for _, blocked := range blockedHosts {
		if lower == blocked || strings.HasSuffix(lower, "."+blocked) {
			return true
		}
	}
	return false
}

// Client safely fetches external web pages with basic SSRF/size/timeout guards.
type Client struct {
	UserAgent    string
	HTTPClient   *http.Client
	MaxBytes     int64
	AllowPrivate bool
	cache        *cache.Cache[string, Page]
}

// NewClient creates a client with conservative defaults.
func NewClient(userAgent string) *Client {
	if strings.TrimSpace(userAgent) == "" {
		userAgent = "restaurant-pull-local-test-bench/0.1"
	}
	return &Client{
		UserAgent:  userAgent,
		HTTPClient: &http.Client{Timeout: 10 * time.Second},
		MaxBytes:   2 << 20,
		cache:      cache.New[string, Page](128, 10*time.Minute),
	}
}

// ClearCache clears cached fetched pages.
func (c *Client) ClearCache() {
	if c != nil {
		c.cache.Clear()
	}
}

// FetchPage validates and fetches a website URL, then parses its content.
func (c *Client) FetchPage(ctx context.Context, rawURL string) (Page, error) {
	startURL, err := validateFetchURL(rawURL, c.AllowPrivate)
	if err != nil {
		return Page{}, err
	}
	cacheKey := startURL.String()
	if cached, ok := c.cache.Get(cacheKey); ok {
		return clonePage(cached), nil
	}

	baseClient := c.HTTPClient
	if baseClient == nil {
		baseClient = &http.Client{Timeout: 10 * time.Second}
	}
	clientCopy := *baseClient
	clientCopy.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("too many redirects")
		}
		_, err := validateFetchURL(req.URL.String(), c.AllowPrivate)
		if err != nil {
			return fmt.Errorf("blocked redirect: %w", err)
		}
		return nil
	}

	userAgent := strings.TrimSpace(c.UserAgent)
	if userAgent == "" {
		userAgent = "restaurant-pull-local-test-bench/0.1"
	}
	maxBytes := c.MaxBytes
	if maxBytes <= 0 {
		maxBytes = 2 << 20
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, startURL.String(), nil)
	if err != nil {
		return Page{}, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml")

	resp, err := clientCopy.Do(req)
	if err != nil {
		return Page{}, fmt.Errorf("website fetch failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Page{}, fmt.Errorf("website returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return Page{}, fmt.Errorf("read website response: %w", err)
	}
	if int64(len(body)) > maxBytes {
		return Page{}, errors.New("website response exceeded size limit")
	}

	finalURL := startURL.String()
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	page := ParseHTML(body, finalURL)
	page.URL = finalURL
	c.cache.Set(cacheKey, clonePage(page))
	return page, nil
}

func clonePage(page Page) Page {
	page.Links = append([]string{}, page.Links...)
	page.Places = append([]StructuredPlace{}, page.Places...)
	return page
}

func validateFetchURL(raw string, allowPrivate bool) (*url.URL, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("invalid URL: %w", err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, fmt.Errorf("unsupported URL scheme %q", parsed.Scheme)
	}
	if parsed.Hostname() == "" {
		return nil, errors.New("URL host is required")
	}
	if parsed.User != nil {
		return nil, errors.New("URL credentials are not allowed")
	}

	host := strings.ToLower(parsed.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		if !allowPrivate {
			return nil, errors.New("localhost URLs are not allowed")
		}
	}

	ips, err := net.LookupIP(host)
	if err != nil || len(ips) == 0 {
		return nil, fmt.Errorf("could not resolve URL host: %w", err)
	}
	for _, ip := range ips {
		if isForbiddenIP(ip, allowPrivate) {
			return nil, fmt.Errorf("URL resolves to disallowed address %s", ip.String())
		}
	}
	return parsed, nil
}

func isForbiddenIP(ip net.IP, allowPrivate bool) bool {
	if ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsInterfaceLocalMulticast() {
		return true
	}
	if ip.IsLoopback() || ip.IsPrivate() {
		return !allowPrivate
	}
	return false
}

// ParseHTML extracts visible text, metadata, links, and structured restaurant
// address data from an HTML page.
func ParseHTML(data []byte, baseURL string) Page {
	page := Page{}
	var base *url.URL
	if parsed, err := url.Parse(baseURL); err == nil {
		base = parsed
	}

	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return page
	}

	var textBuilder strings.Builder
	seenLinks := make(map[string]bool)
	seenPlaces := make(map[string]bool)
	var ldScripts []string

	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode {
			switch node.Data {
			case "script":
				if strings.Contains(strings.ToLower(attrValue(node, "type")), "ld+json") {
					ldScripts = append(ldScripts, nodeTextRaw(node))
				}
				return
			case "style", "noscript", "svg":
				return
			case "title":
				page.Title = strings.TrimSpace(nodeTextRaw(node))
				return
			case "meta":
				name := strings.ToLower(attrValue(node, "name"))
				property := strings.ToLower(attrValue(node, "property"))
				content := strings.TrimSpace(attrValue(node, "content"))
				if content != "" {
					if (name == "description" || property == "og:description") && page.Description == "" {
						page.Description = content
					}
					if (property == "og:title" || name == "og:title") && page.Title == "" {
						page.Title = content
					}
				}
			case "a":
				href := attrValue(node, "href")
				if href != "" {
					if resolved := resolveLink(base, href); resolved != "" && !seenLinks[resolved] {
						seenLinks[resolved] = true
						page.Links = append(page.Links, resolved)
					}
				}
			case "br", "p", "div", "li", "h1", "h2", "h3", "h4", "section":
				textBuilder.WriteByte('\n')
			}
		}
		if node.Type == html.TextNode {
			textBuilder.WriteString(node.Data)
			textBuilder.WriteByte(' ')
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(doc)
	page.Text = collapseWhitespace(textBuilder.String())

	for _, script := range ldScripts {
		for _, place := range parseStructuredPlaces(script) {
			key := strings.ToLower(place.Name + "|" + place.Address)
			if place.Address == "" || seenPlaces[key] {
				continue
			}
			seenPlaces[key] = true
			page.Places = append(page.Places, place)
		}
	}
	return page
}

var locationPathKeywords = map[string]bool{
	"location": true, "locations": true, "contact": true, "contact-us": true,
	"find-us": true, "findus": true, "branches": true, "branch": true,
	"stores": true, "store-locator": true, "our-locations": true,
	"visit": true, "visit-us": true,
}

// LocationPageLinks returns same-site links from a parsed page whose path
// looks like a locations/contact/branch page. It preserves page link order and
// excludes the page itself.
func LocationPageLinks(page Page) []string {
	base, err := url.Parse(strings.TrimSpace(page.URL))
	if err != nil || base.Hostname() == "" {
		return nil
	}
	baseHost := normalizeWebsiteHost(base.Hostname())
	basePath := strings.TrimRight(base.Path, "/")
	links := make([]string, 0, 3)
	seen := make(map[string]bool)
	for _, raw := range page.Links {
		parsed, err := url.Parse(strings.TrimSpace(raw))
		if err != nil {
			continue
		}
		if parsed.Scheme == "" || parsed.Host == "" {
			parsed = base.ResolveReference(parsed)
		}
		if parsed.Scheme != "http" && parsed.Scheme != "https" {
			continue
		}
		if normalizeWebsiteHost(parsed.Hostname()) != baseHost {
			continue
		}
		if !looksLikeLocationPath(parsed.Path) {
			continue
		}
		parsed.Fragment = ""
		candidate := parsed.String()
		if candidate == strings.TrimRight(page.URL, "/") || strings.TrimRight(parsed.Path, "/") == basePath {
			continue
		}
		if seen[candidate] {
			continue
		}
		seen[candidate] = true
		links = append(links, candidate)
	}
	return links
}

func normalizeWebsiteHost(host string) string {
	lower := strings.ToLower(strings.TrimSpace(host))
	return strings.TrimPrefix(lower, "www.")
}

func looksLikeLocationPath(path string) bool {
	for _, segment := range strings.Split(strings.ToLower(path), "/") {
		segment = strings.TrimSpace(segment)
		if segment == "" {
			continue
		}
		if idx := strings.LastIndex(segment, "."); idx > 0 {
			segment = segment[:idx]
		}
		if locationPathKeywords[segment] {
			return true
		}
	}
	return false
}

func resolveLink(base *url.URL, href string) string {
	parsed, err := url.Parse(strings.TrimSpace(href))
	if err != nil {
		return ""
	}
	if base != nil {
		parsed = base.ResolveReference(parsed)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return ""
	}
	return parsed.String()
}

func attrValue(node *html.Node, name string) string {
	for _, attr := range node.Attr {
		if strings.EqualFold(attr.Key, name) {
			return attr.Val
		}
	}
	return ""
}

func nodeTextRaw(node *html.Node) string {
	var builder strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			builder.WriteString(n.Data)
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(node)
	return html.UnescapeString(builder.String())
}

func collapseWhitespace(value string) string {
	lines := strings.Split(value, "\n")
	seen := make(map[string]bool)
	cleaned := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.Join(strings.Fields(line), " ")
		line = strings.TrimSpace(line)
		if line == "" || seen[line] {
			continue
		}
		seen[line] = true
		cleaned = append(cleaned, line)
	}
	return strings.Join(cleaned, "\n")
}

func parseStructuredPlaces(raw string) []StructuredPlace {
	var data any
	if err := json.Unmarshal([]byte(strings.TrimSpace(raw)), &data); err != nil {
		return nil
	}
	var places []StructuredPlace
	var find func(any)
	find = func(value any) {
		switch typed := value.(type) {
		case []any:
			for _, item := range typed {
				find(item)
			}
		case map[string]any:
			name, _ := typed["name"].(string)
			addressValue, hasAddress := typed["address"]
			if hasAddress {
				if address := addressFromJSONLD(addressValue); address != "" {
					places = append(places, StructuredPlace{
						Name:    strings.TrimSpace(name),
						Address: address,
					})
				}
			}
			for _, nested := range typed {
				find(nested)
			}
		}
	}
	find(data)
	return places
}

func addressFromJSONLD(value any) string {
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	case map[string]any:
		street, _ := typed["streetAddress"].(string)
		city, _ := typed["addressLocality"].(string)
		region, _ := typed["addressRegion"].(string)
		postal, _ := typed["postalCode"].(string)
		street = strings.TrimSpace(street)
		city = strings.TrimSpace(city)
		region = strings.TrimSpace(region)
		postal = strings.TrimSpace(postal)
		parts := make([]string, 0, 3)
		if street != "" {
			parts = append(parts, street)
		}
		if city != "" {
			parts = append(parts, city)
		}
		regionPostal := strings.TrimSpace(strings.Join([]string{region, postal}, " "))
		if regionPostal != "" {
			parts = append(parts, regionPostal)
		}
		return strings.Join(parts, ", ")
	case []any:
		for _, item := range typed {
			if address := addressFromJSONLD(item); address != "" {
				return address
			}
		}
	}
	return ""
}
