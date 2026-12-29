package website

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestExtractLinksFiltersSocialAndDeduplicates(t *testing.T) {
	text := "Check https://www.instagram.com/p/ABC/ and https://jssteakfrites.example/menu). Also https://twitter.com/foo and https://jssteakfrites.example/menu"
	links := ExtractLinks(text)
	if len(links) != 1 || links[0] != "https://jssteakfrites.example/menu" {
		t.Errorf("ExtractLinks() = %v, want only restaurant website", links)
	}
}

func TestParseHTMLCollectsTitleTextAndStructuredAddress(t *testing.T) {
	html := []byte(`<html><head>
		<title>Joe's Pizza | NYC</title>
		<meta name="description" content="Best slice in the city" />
		<script type="application/ld+json">{"@context":"https://schema.org","@type":"Restaurant","name":"Joe's Pizza","address":{"@type":"PostalAddress","streetAddress":"7 Carmine St","addressLocality":"New York","addressRegion":"NY","postalCode":"10014"}}</script>
		<script>var ignored = "script text";</script>
	</head><body>
		<h1>Joe's Pizza</h1>
		<p>Visit us at 7 Carmine St, New York, NY 10014.</p>
		<a href="/menu">Menu</a>
		<style>.hidden { color: red; }</style>
	</body></html>`)
	page := ParseHTML(html, "https://joespizza.example/")
	if page.Title != "Joe's Pizza | NYC" {
		t.Errorf("Title = %q", page.Title)
	}
	if page.Description != "Best slice in the city" {
		t.Errorf("Description = %q", page.Description)
	}
	if !strings.Contains(page.Text, "7 Carmine St, New York, NY 10014") {
		t.Errorf("Text = %q, missing address", page.Text)
	}
	if strings.Contains(page.Text, "ignored") || strings.Contains(page.Text, "color: red") {
		t.Errorf("Text contains script/style content: %q", page.Text)
	}
	if len(page.Places) != 1 {
		t.Fatalf("Places = %+v, want 1", page.Places)
	}
	if page.Places[0].Name != "Joe's Pizza" || page.Places[0].Address != "7 Carmine St, New York, NY 10014" {
		t.Errorf("Place = %+v", page.Places[0])
	}
	if len(page.Links) != 1 || page.Links[0] != "https://joespizza.example/menu" {
		t.Errorf("Links = %v", page.Links)
	}
}

func TestParseHTMLCollectsMultipleStructuredPlaces(t *testing.T) {
	html := []byte(`<html><head><script type="application/ld+json">
		[{"@context":"https://schema.org","@type":"Restaurant","name":"Spot","address":{"@type":"PostalAddress","streetAddress":"10 King St","addressLocality":"Toronto","addressRegion":"ON","postalCode":"M5H 2N2"}},
		 {"@context":"https://schema.org","@type":"Restaurant","name":"Spot","address":{"@type":"PostalAddress","streetAddress":"20 Queen St","addressLocality":"Toronto","addressRegion":"ON","postalCode":"M5H 2N2"}}]
	</script></head><body><p>Two locations</p></body></html>`)
	page := ParseHTML(html, "https://spot.example/locations")
	if len(page.Places) != 2 {
		t.Fatalf("Places = %+v, want 2", page.Places)
	}
	if page.Places[0].Address != "10 King St, Toronto, ON M5H 2N2" || page.Places[1].Address != "20 Queen St, Toronto, ON M5H 2N2" {
		t.Errorf("Places = %+v, want both addresses", page.Places)
	}
}

func TestLocationPageLinksFiltersSameSiteLocationPaths(t *testing.T) {
	page := Page{
		URL: "https://spot.example/",
		Links: []string{
			"https://spot.example/locations",
			"https://www.spot.example/contact",
			"https://spot.example/locations/downtown",
			"https://spot.example/about",
			"https://spot.example/menu",
			"https://other.example/locations",
			"https://spot.example/",
		},
	}
	got := LocationPageLinks(page)
	want := []string{
		"https://spot.example/locations",
		"https://www.spot.example/contact",
		"https://spot.example/locations/downtown",
	}
	if len(got) != len(want) {
		t.Fatalf("LocationPageLinks() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("LocationPageLinks()[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestValidateFetchURLBlocksUnsafeTargets(t *testing.T) {
	unsafe := []string{
		"file:///etc/passwd",
		"ftp://example.com/file",
		"http://127.0.0.1/admin",
		"http://localhost/",
		"http://192.168.1.10/",
		"http://169.254.169.254/latest/meta-data",
		"javascript:alert(1)",
	}
	for _, raw := range unsafe {
		if _, err := validateFetchURL(raw, false); err == nil {
			t.Errorf("validateFetchURL(%q) error = nil, want blocked", raw)
		}
	}
	if _, err := validateFetchURL("https://8.8.8.8/restaurant", false); err != nil {
		t.Errorf("validateFetchURL(public IP) error = %v, want allowed", err)
	}
}

func TestClientFetchPageSuccessAndHeaders(t *testing.T) {
	var gotUA string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		_, _ = w.Write([]byte(`<html><head><title>Test Site</title></head><body><p>Dinner at Joe's Pizza, 7 Carmine St, New York, NY 10014</p></body></html>`))
	}))
	defer server.Close()

	client := &Client{
		UserAgent:    "restaurant-pull-test/0.1",
		HTTPClient:   server.Client(),
		MaxBytes:     1 << 20,
		AllowPrivate: true,
	}
	page, err := client.FetchPage(context.Background(), server.URL)
	if err != nil {
		t.Fatalf("FetchPage() error = %v", err)
	}
	if gotUA != "restaurant-pull-test/0.1" {
		t.Errorf("User-Agent = %q", gotUA)
	}
	if page.Title != "Test Site" || !strings.Contains(page.Text, "Joe's Pizza") {
		t.Errorf("page = %+v", page)
	}
}

func TestClientCachesPagesAndClearCache(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		_, _ = w.Write([]byte(`<html><head><title>Test Site</title></head><body><p>Visit 7 Carmine St, New York, NY 10014</p></body></html>`))
	}))
	defer server.Close()

	client := NewClient("restaurant-pull-test/0.1")
	client.HTTPClient = server.Client()
	client.AllowPrivate = true
	page, err := client.FetchPage(context.Background(), server.URL)
	if err != nil {
		t.Fatalf("FetchPage() error = %v", err)
	}
	if page.Title != "Test Site" {
		t.Errorf("Title = %q", page.Title)
	}
	if _, err := client.FetchPage(context.Background(), server.URL); err != nil {
		t.Fatalf("second FetchPage() error = %v", err)
	}
	if calls != 1 {
		t.Errorf("server calls = %d, want 1 with cache", calls)
	}
	client.ClearCache()
	if _, err := client.FetchPage(context.Background(), server.URL); err != nil {
		t.Fatalf("post-clear FetchPage() error = %v", err)
	}
	if calls != 2 {
		t.Errorf("server calls after ClearCache = %d, want 2", calls)
	}
}

func TestClientFetchPageErrorsAndLimits(t *testing.T) {
	t.Run("private URL blocked", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			t.Error("server should not be called")
		}))
		defer server.Close()
		client := &Client{UserAgent: "test", HTTPClient: server.Client(), MaxBytes: 1 << 20, AllowPrivate: false}
		if _, err := client.FetchPage(context.Background(), server.URL); err == nil {
			t.Fatal("FetchPage(private URL) error = nil, want error")
		}
	})

	t.Run("non-200", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "nope", http.StatusNotFound)
		}))
		defer server.Close()
		client := &Client{UserAgent: "test", HTTPClient: server.Client(), MaxBytes: 1 << 20, AllowPrivate: true}
		if _, err := client.FetchPage(context.Background(), server.URL); err == nil {
			t.Fatal("FetchPage(404) error = nil, want error")
		}
	})

	t.Run("size limit", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(strings.Repeat("a", 256)))
		}))
		defer server.Close()
		client := &Client{UserAgent: "test", HTTPClient: server.Client(), MaxBytes: 64, AllowPrivate: true}
		if _, err := client.FetchPage(context.Background(), server.URL); err == nil {
			t.Fatal("FetchPage(large) error = nil, want error")
		}
	})
}

func TestNewClientDefaults(t *testing.T) {
	client := NewClient("")
	if client.UserAgent == "" || client.HTTPClient == nil || client.HTTPClient.Timeout == 0 || client.MaxBytes <= 0 {
		t.Errorf("defaults incomplete: %+v", client)
	}
	if client.AllowPrivate {
		t.Error("AllowPrivate should default false")
	}
}
