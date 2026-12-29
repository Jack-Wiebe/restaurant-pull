package instagram

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseURLAcceptsPostAndReelLinks(t *testing.T) {
	tests := []struct {
		name          string
		raw           string
		wantCanonical string
		wantEmbedPath string
	}{
		{
			name:          "post",
			raw:           "https://www.instagram.com/p/ABC123/",
			wantCanonical: "https://www.instagram.com/p/ABC123/",
			wantEmbedPath: "/p/ABC123/embed/captioned/",
		},
		{
			name:          "reel without www and query",
			raw:           "https://instagram.com/reel/XyZ_-9/?igsh=abc",
			wantCanonical: "https://www.instagram.com/reel/XyZ_-9/",
			wantEmbedPath: "/reel/XyZ_-9/embed/captioned/",
		},
		{
			name:          "mobile reels plural normalized",
			raw:           "https://m.instagram.com/reels/ReelCode9",
			wantCanonical: "https://www.instagram.com/reel/ReelCode9/",
			wantEmbedPath: "/reel/ReelCode9/embed/captioned/",
		},
		{
			name:          "http upgraded to https",
			raw:           "http://instagram.com/p/HttpCode/",
			wantCanonical: "https://www.instagram.com/p/HttpCode/",
			wantEmbedPath: "/p/HttpCode/embed/captioned/",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parsed, err := ParseURL(tt.raw)
			if err != nil {
				t.Fatalf("ParseURL(%q) error = %v", tt.raw, err)
			}
			if parsed.CanonicalURL != tt.wantCanonical {
				t.Errorf("CanonicalURL = %q, want %q", parsed.CanonicalURL, tt.wantCanonical)
			}
			if parsed.EmbedPath != tt.wantEmbedPath {
				t.Errorf("EmbedPath = %q, want %q", parsed.EmbedPath, tt.wantEmbedPath)
			}
		})
	}
}

func TestParseURLAcceptsProfileLinks(t *testing.T) {
	tests := []struct {
		name          string
		raw           string
		wantCanonical string
		wantHandle    string
	}{
		{
			name:          "profile with trailing slash",
			raw:           "https://www.instagram.com/lambosdeli/",
			wantCanonical: "https://www.instagram.com/lambosdeli/",
			wantHandle:    "lambosdeli",
		},
		{
			name:          "profile without trailing slash and query",
			raw:           "https://instagram.com/LamboSDeli?hl=en",
			wantCanonical: "https://www.instagram.com/lambosdeli/",
			wantHandle:    "lambosdeli",
		},
		{
			name:          "mobile profile with dot underscore",
			raw:           "https://m.instagram.com/moo_shu.ice/",
			wantCanonical: "https://www.instagram.com/moo_shu.ice/",
			wantHandle:    "moo_shu.ice",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parsed, err := ParseURL(tt.raw)
			if err != nil {
				t.Fatalf("ParseURL(%q) error = %v", tt.raw, err)
			}
			if parsed.Kind != "profile" || parsed.Handle != tt.wantHandle {
				t.Errorf("Kind/Handle = %q/%q, want profile/%q", parsed.Kind, parsed.Handle, tt.wantHandle)
			}
			if parsed.CanonicalURL != tt.wantCanonical {
				t.Errorf("CanonicalURL = %q, want %q", parsed.CanonicalURL, tt.wantCanonical)
			}
			if parsed.EmbedPath != "" {
				t.Errorf("EmbedPath = %q, want empty for profile URL", parsed.EmbedPath)
			}
		})
	}
}

func TestParseURLRejectsUnsupportedLinks(t *testing.T) {
	tests := []struct {
		name string
		raw  string
	}{
		{name: "empty", raw: "   "},
		{name: "reserved explore", raw: "https://www.instagram.com/explore/"},
		{name: "reserved p", raw: "https://www.instagram.com/p/"},
		{name: "reserved reel", raw: "https://www.instagram.com/reel/"},
		{name: "profile subpath", raw: "https://www.instagram.com/jackwiebe/reels/"},
		{name: "invalid profile chars", raw: "https://www.instagram.com/bad handle/"},
		{name: "story", raw: "https://www.instagram.com/stories/jackwiebe/123/"},
		{name: "other host", raw: "https://evil.example/p/ABC123/"},
		{name: "suffix host", raw: "https://instagram.com.evil.example/p/ABC123/"},
		{name: "missing shortcode", raw: "https://www.instagram.com/p/"},
		{name: "extra path", raw: "https://www.instagram.com/p/ABC123/extra/"},
		{name: "bad shortcode chars", raw: "https://www.instagram.com/p/ABC%20BAD/"},
		{name: "no scheme", raw: "www.instagram.com/p/ABC123/"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseURL(tt.raw)
			if err == nil {
				t.Fatalf("ParseURL(%q) error = nil, want error", tt.raw)
			}
			if !errors.Is(err, ErrUnsupportedURL) {
				t.Errorf("error = %v, want ErrUnsupportedURL", err)
			}
		})
	}
}

func TestParseCaptionHTMLUnescaped(t *testing.T) {
	html := []byte(`<html><script>s.handle({"shortcode_media":{"edge_media_to_caption":{"edges":[{"node":{"text":"Joe's Pizza, 7 Carmine St\nNew York, NY 10014"}}]}}});</script></html>`)
	got, err := ParseCaptionHTML(html)
	if err != nil {
		t.Fatalf("ParseCaptionHTML() error = %v", err)
	}
	want := "Joe's Pizza, 7 Carmine St\nNew York, NY 10014"
	if got != want {
		t.Errorf("caption = %q, want %q", got, want)
	}
}

func TestParseCaptionHTMLUnescapesJSWrapper(t *testing.T) {
	// Mirrors the escaped JS-string wrapper found in Instagram's embed page.
	html := []byte(`<script>requireLazy(["ServerJS"],function(){var s=(new ServerJS());s.handle({"x":"{\"shortcode_media\":{\"edge_media_to_caption\":{\"edges\":[{\"node\":{\"text\":\"Lunch at Joe's Pizza \\ud83c\\udf55 \\u0040tag \\nNext line \\\"quoted\\\"\"}}]}}}"});});</script>`)
	got, err := ParseCaptionHTML(html)
	if err != nil {
		t.Fatalf("ParseCaptionHTML() error = %v", err)
	}
	want := "Lunch at Joe's Pizza 🍕 @tag \nNext line \"quoted\""
	if got != want {
		t.Errorf("caption = %q, want %q", got, want)
	}
}

func TestEmbedFetcherCachesPostAndClearCache(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		_, _ = w.Write([]byte(`<span class="UsernameText">notte.ristorante</span><script>{"edge_media_to_caption":{"edges":[{"node":{"text":"9 Church Street, Toronto"}}]}}</script>`))
	}))
	defer server.Close()

	fetcher := NewEmbedFetcher("restaurant-pull-test/0.1")
	fetcher.BaseURL = server.URL
	fetcher.HTTPClient = server.Client()
	content, err := fetcher.FetchPost(context.Background(), "https://www.instagram.com/p/CacheTest/")
	if err != nil {
		t.Fatalf("FetchPost() error = %v", err)
	}
	if content.Caption != "9 Church Street, Toronto" || content.AuthorHandle != "notte.ristorante" {
		t.Errorf("content = %+v", content)
	}
	if _, err := fetcher.FetchPost(context.Background(), "https://www.instagram.com/p/CacheTest/"); err != nil {
		t.Fatalf("second FetchPost() error = %v", err)
	}
	if calls != 1 {
		t.Errorf("server calls = %d, want 1 with cache", calls)
	}
	fetcher.ClearCache()
	if _, err := fetcher.FetchPost(context.Background(), "https://www.instagram.com/p/CacheTest/"); err != nil {
		t.Fatalf("post-clear FetchPost() error = %v", err)
	}
	if calls != 2 {
		t.Errorf("server calls after ClearCache = %d, want 2", calls)
	}
}

func TestParsePostHTMLFindsCaptionAndAuthorHandle(t *testing.T) {
	html := []byte(`<html><body>
		<span class="UsernameText">notte.ristorante</span>
		<script>{"edge_media_to_caption":{"edges":[{"node":{"text":"Three pastas\n📍 9 Church Street, Toronto"}}]}}</script>
	</body></html>`)
	content, err := ParsePostHTML(html)
	if err != nil {
		t.Fatalf("ParsePostHTML() error = %v", err)
	}
	if content.Caption != "Three pastas\n📍 9 Church Street, Toronto" {
		t.Errorf("Caption = %q", content.Caption)
	}
	if content.AuthorHandle != "notte.ristorante" {
		t.Errorf("AuthorHandle = %q, want notte.ristorante", content.AuthorHandle)
	}

	jsonOnly := []byte(`<script>{"edge_media_to_caption":{"edges":[{"node":{"text":"Lunch"}}]},"contextJSON":"{\"username\":\"Lambo_Official\"}"}</script>`)
	content, err = ParsePostHTML(jsonOnly)
	if err != nil {
		t.Fatalf("ParsePostHTML(json) error = %v", err)
	}
	if content.AuthorHandle != "lambo_official" {
		t.Errorf("AuthorHandle(json) = %q, want lambo_official", content.AuthorHandle)
	}
}

func TestParseCaptionHTMLFailures(t *testing.T) {
	tests := []struct {
		name string
		html string
	}{
		{name: "no caption marker", html: `<html><body>login required</body></html>`},
		{name: "empty caption", html: `<script>{"edge_media_to_caption":{"edges":[{"node":{"text":"   "}}]}}</script>`},
		{name: "no text key", html: `<script>{"edge_media_to_caption":{"edges":[]}}</script>`},
		{name: "malformed text value", html: `<script>{"edge_media_to_caption":{"edges":[{"node":{"text":"unterminated}}]}}</script>`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseCaptionHTML([]byte(tt.html))
			if err == nil {
				t.Fatal("ParseCaptionHTML() error = nil, want error")
			}
		})
	}
}

func TestEmbedFetcherFetchesCaptionAndSendsHeaders(t *testing.T) {
	var gotPath, gotUA string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotUA = r.Header.Get("User-Agent")
		_, _ = w.Write([]byte(`<script>{"edge_media_to_caption":{"edges":[{"node":{"text":"Via Carota, 51 Grove St, New York, NY 10014"}}]}}</script>`))
	}))
	defer server.Close()

	fetcher := &EmbedFetcher{
		BaseURL:    server.URL,
		UserAgent:  "restaurant-pull-test/0.1",
		HTTPClient: server.Client(),
		MaxBytes:   1 << 20,
	}
	caption, err := fetcher.FetchCaption(context.Background(), "https://www.instagram.com/reel/AbC_1/")
	if err != nil {
		t.Fatalf("FetchCaption() error = %v", err)
	}
	if caption != "Via Carota, 51 Grove St, New York, NY 10014" {
		t.Errorf("caption = %q", caption)
	}
	if gotPath != "/reel/AbC_1/embed/captioned/" {
		t.Errorf("request path = %q", gotPath)
	}
	if gotUA != "restaurant-pull-test/0.1" {
		t.Errorf("User-Agent = %q, want test UA", gotUA)
	}
}

func TestEmbedFetcherErrors(t *testing.T) {
	tests := []struct {
		name    string
		handler http.HandlerFunc
		max     int64
		url     string
	}{
		{
			name: "non-200",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				http.Error(w, "blocked", http.StatusTooManyRequests)
			},
			url: "https://instagram.com/p/ABC/",
		},
		{
			name: "oversized body",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(strings.Repeat("a", 64)))
			},
			max: 20,
			url: "https://instagram.com/p/ABC/",
		},
		{
			name: "no caption in html",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte("<html>login wall</html>"))
			},
			url: "https://instagram.com/p/ABC/",
		},
		{
			name: "unsupported URL",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				t.Error("HTTP request should not run for unsupported URL")
			},
			url: "https://instagram.com/not-a-post/",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(tt.handler)
			defer server.Close()
			fetcher := &EmbedFetcher{
				BaseURL:    server.URL,
				UserAgent:  "test",
				HTTPClient: server.Client(),
				MaxBytes:   tt.max,
			}
			_, err := fetcher.FetchCaption(context.Background(), tt.url)
			if err == nil {
				t.Fatal("FetchCaption() error = nil, want error")
			}
		})
	}
}

func TestNewEmbedFetcherDefaults(t *testing.T) {
	fetcher := NewEmbedFetcher("ua")
	if fetcher.BaseURL != "https://www.instagram.com" {
		t.Errorf("BaseURL = %q", fetcher.BaseURL)
	}
	if fetcher.UserAgent != "ua" {
		t.Errorf("UserAgent = %q", fetcher.UserAgent)
	}
	if fetcher.HTTPClient == nil || fetcher.HTTPClient.Timeout == 0 {
		t.Error("HTTPClient missing or has no timeout")
	}
	if fetcher.MaxBytes <= 0 {
		t.Error("MaxBytes must be positive")
	}
}
