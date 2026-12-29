package instagram

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestExtractProfileHandles(t *testing.T) {
	text := "Lunch at @jssteakfrites and check https://www.instagram.com/Another_Spot/ and https://www.instagram.com/p/Post123/ for more. @jssteakfrites"
	got := ExtractProfileHandles(text)
	want := []string{"jssteakfrites", "another_spot"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("ExtractProfileHandles() = %v, want %v", got, want)
	}
}

func TestExtractProfileHandlesIgnoresEmailsAndReservedPaths(t *testing.T) {
	got := ExtractProfileHandles("contact hello@example.com or visit https://instagram.com/p/ABC/ and https://instagram.com/explore/")
	if len(got) != 0 {
		t.Errorf("ExtractProfileHandles() = %v, want none", got)
	}
}

func TestParseProfilePageHTMLWithAnonymousTitleAndBio(t *testing.T) {
	html := []byte(`<html><head>
		<title>J&#039;s Steak Frites (&#064;jssteakfrites) • Instagram photos and videos</title>
		<meta property="og:title" content="J&#039;s Steak Frites (&#064;jssteakfrites) • Instagram photos and videos" />
		<meta property="og:description" content="22K Followers, 784 Following, 625 Posts" />
	</head><body>
		<div class="_ap3a _aaco _aacu _aacy _aad6 _aade">577 College St, Toronto, ON<br><a href="https://jssteakfrites.example/menu">Menu</a></div>
	</body></html>`)
	profile := ParseProfilePageHTML(html, "jssteakfrites")
	if profile.FullName != "J's Steak Frites" {
		t.Errorf("FullName = %q, want J's Steak Frites", profile.FullName)
	}
	if !strings.Contains(profile.Bio, "577 College St") {
		t.Errorf("Bio = %q, want address", profile.Bio)
	}
	if profile.MetaDescription != "22K Followers, 784 Following, 625 Posts" {
		t.Errorf("MetaDescription = %q", profile.MetaDescription)
	}
	if len(profile.WebsiteLinks) != 1 || profile.WebsiteLinks[0] != "https://jssteakfrites.example/menu" {
		t.Errorf("WebsiteLinks = %v", profile.WebsiteLinks)
	}
}

func TestParseProfilePageHTMLIgnoresBodyAndSVGTitles(t *testing.T) {
	html := []byte(`<html><head>
		<title> (&#064;shawarma.almouna) • Instagram photos and videos</title>
		<meta property="og:title" content=" (&#064;shawarma.almouna) • Instagram photos and videos" />
	</head><body>
		<svg><title>Down chevron icon</title></svg>
		<div><title>Posts</title></div>
		<div class="_ap3a _aaco">Mediterranean food<br>1266 Wellington street west Ottawa<br>K1Y 3A5</div>
	</body></html>`)
	profile := ParseProfilePageHTML(html, "shawarma.almouna")
	if profile.FullName != "" {
		t.Errorf("FullName = %q, want empty for blank profile display name", profile.FullName)
	}
	if profile.PageTitle != "(@shawarma.almouna) • Instagram photos and videos" {
		t.Errorf("PageTitle = %q, want head title only", profile.PageTitle)
	}
	if !strings.Contains(profile.Bio, "1266 Wellington street west Ottawa") {
		t.Errorf("Bio = %q, want address", profile.Bio)
	}
}

func TestParseProfileEmbedHTMLFindsIdentityAndCaptions(t *testing.T) {
	html := []byte(`<html><script>requireLazy(["ServerJS"],function(){var s=(new ServerJS());s.handle({"x":"{\"props\":{\"full_name\":\"J's Steak Frites\",\"username\":\"jssteakfrites\"},\"edge_media_to_caption\":{\"edges\":[{\"node\":{\"text\":\"Halal Steak Night Toronto \\n\\n\\\\ud83d\\\\udccd577 College St.\\n\\nGreat steaks!\"}}]}}"});
	"y":"{\"edge_media_to_caption\":{\"edges\":[{\"node\":{\"text\":\"Second post caption\"}}]}}"}</script></html>`)
	profile := ParseProfileEmbedHTML(html, "jssteakfrites")
	if profile.FullName != "J's Steak Frites" {
		t.Errorf("FullName = %q, want J's Steak Frites", profile.FullName)
	}
	if len(profile.PostCaptions) < 2 {
		t.Fatalf("PostCaptions = %v, want at least 2", profile.PostCaptions)
	}
	if !strings.Contains(profile.PostCaptions[0], "577 College St") {
		t.Errorf("first caption = %q", profile.PostCaptions[0])
	}
}

func TestProfileClientFetchesPageAndEmbed(t *testing.T) {
	var mu sync.Mutex
	var gotPagePath, gotEmbedPath, gotUA string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotUA = r.Header.Get("User-Agent")
		switch r.URL.Path {
		case "/jssteakfrites/":
			gotPagePath = r.URL.Path
		case "/jssteakfrites/embed/":
			gotEmbedPath = r.URL.Path
		}
		mu.Unlock()
		switch r.URL.Path {
		case "/jssteakfrites/":
			_, _ = w.Write([]byte(`<html><head><title>J&#039;s Steak Frites (@jssteakfrites) • Instagram photos and videos</title></head></html>`))
		case "/jssteakfrites/embed/":
			_, _ = w.Write([]byte(`<script>\"full_name\":\"J's Steak Frites\"</script>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := &ProfileClient{
		BaseURL:    server.URL,
		UserAgent:  "restaurant-pull-test/0.1",
		HTTPClient: server.Client(),
		MaxBytes:   1 << 20,
	}
	profile, err := client.FetchProfile(context.Background(), "@jssteakfrites")
	if err != nil {
		t.Fatalf("FetchProfile() error = %v", err)
	}
	mu.Lock()
	pagePath, embedPath, ua := gotPagePath, gotEmbedPath, gotUA
	mu.Unlock()
	if pagePath != "/jssteakfrites/" || embedPath != "/jssteakfrites/embed/" {
		t.Errorf("paths = %q/%q", pagePath, embedPath)
	}
	if ua != "restaurant-pull-test/0.1" {
		t.Errorf("User-Agent = %q", ua)
	}
	if profile.FullName != "J's Steak Frites" {
		t.Errorf("FullName = %q", profile.FullName)
	}
}

func TestProfileClientFetchesPageAndEmbedConcurrently(t *testing.T) {
	var active, maxConcurrent int32
	var readyOnce sync.Once
	ready := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		current := atomic.AddInt32(&active, 1)
		for {
			previous := atomic.LoadInt32(&maxConcurrent)
			if current <= previous || atomic.CompareAndSwapInt32(&maxConcurrent, previous, current) {
				break
			}
		}
		if current == 2 {
			readyOnce.Do(func() { close(ready) })
		}
		select {
		case <-ready:
		case <-time.After(250 * time.Millisecond):
		}
		atomic.AddInt32(&active, -1)
		if strings.HasSuffix(r.URL.Path, "/embed/") {
			_, _ = w.Write([]byte(`<script>\"full_name\":\"J's Steak Frites\"</script>`))
			return
		}
		_, _ = w.Write([]byte(`<html><head><title>J&#039;s Steak Frites (@jssteakfrites) • Instagram photos and videos</title></head></html>`))
	}))
	defer server.Close()

	client := NewProfileClient("test")
	client.BaseURL = server.URL
	client.HTTPClient = server.Client()
	profile, err := client.FetchProfile(context.Background(), "jssteakfrites")
	if err != nil {
		t.Fatalf("FetchProfile() error = %v", err)
	}
	if profile.FullName != "J's Steak Frites" {
		t.Errorf("FullName = %q", profile.FullName)
	}
	if got := atomic.LoadInt32(&maxConcurrent); got != 2 {
		t.Errorf("max concurrent page/embed requests = %d, want 2", got)
	}
}

func TestProfileClientToleratesOnePageFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/embed/") {
			_, _ = w.Write([]byte(`<script>\"full_name\":\"Embed Only Name\"</script>`))
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	client := &ProfileClient{BaseURL: server.URL, UserAgent: "test", HTTPClient: server.Client(), MaxBytes: 1 << 20}
	profile, err := client.FetchProfile(context.Background(), "embedonly")
	if err != nil {
		t.Fatalf("FetchProfile() error = %v", err)
	}
	if profile.FullName != "Embed Only Name" {
		t.Errorf("FullName = %q", profile.FullName)
	}
}

func TestProfileClientCachesProfileAndClearCache(t *testing.T) {
	var calls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		if strings.HasSuffix(r.URL.Path, "/embed/") {
			_, _ = w.Write([]byte(`<script>\"full_name\":\"J's Steak Frites\"</script>`))
			return
		}
		_, _ = w.Write([]byte(`<html><head><title>J&#039;s Steak Frites (@jssteakfrites) • Instagram photos and videos</title></head></html>`))
	}))
	defer server.Close()

	client := NewProfileClient("restaurant-pull-test/0.1")
	client.BaseURL = server.URL
	client.HTTPClient = server.Client()
	profile, err := client.FetchProfile(context.Background(), "jssteakfrites")
	if err != nil {
		t.Fatalf("FetchProfile() error = %v", err)
	}
	if profile.FullName != "J's Steak Frites" {
		t.Errorf("FullName = %q", profile.FullName)
	}
	callCount := atomic.LoadInt32(&calls)
	if _, err := client.FetchProfile(context.Background(), "@JSSTEAKFRITES"); err != nil {
		t.Fatalf("second FetchProfile() error = %v", err)
	}
	if got := atomic.LoadInt32(&calls); got != callCount {
		t.Errorf("server calls after cached fetch = %d, want %d", got, callCount)
	}
	client.ClearCache()
	if _, err := client.FetchProfile(context.Background(), "jssteakfrites"); err != nil {
		t.Fatalf("post-clear FetchProfile() error = %v", err)
	}
	if got := atomic.LoadInt32(&calls); got <= callCount {
		t.Errorf("server calls after ClearCache = %d, want > %d", got, callCount)
	}
}

func TestProfileClientErrorsWhenBothPagesFail(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer server.Close()

	client := &ProfileClient{BaseURL: server.URL, UserAgent: "test", HTTPClient: server.Client(), MaxBytes: 1 << 20}
	if _, err := client.FetchProfile(context.Background(), "missing"); err == nil {
		t.Fatal("FetchProfile() error = nil, want error")
	}
	if _, err := client.FetchProfile(context.Background(), "bad handle!"); err == nil {
		t.Fatal("FetchProfile(invalid handle) error = nil, want error")
	}
}
