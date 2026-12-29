package places

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClientSearchTextSendsRequestAndParsesPlaces(t *testing.T) {
	var gotMethod, gotPath, gotKey, gotFieldMask, gotUA string
	var gotBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotKey = r.Header.Get("X-Goog-Api-Key")
		gotFieldMask = r.Header.Get("X-Goog-FieldMask")
		gotUA = r.Header.Get("User-Agent")
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("decode request body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"places":[
			{"displayName":{"text":"The Sandwich King"},"formattedAddress":"1967 Taunton Rd, Clarington, ON L0B 1J0, Canada","location":{"latitude":43.9564486,"longitude":-78.7744397}},
			{"displayName":{"text":"Other Place"},"formattedAddress":"1 Main St, Toronto, ON","location":{"latitude":43.65,"longitude":-79.38}}
		]}`))
	}))
	defer server.Close()

	client := &Client{
		BaseURL:    server.URL,
		APIKey:     "test-key",
		UserAgent:  "restaurant-pull-test/0.1",
		HTTPClient: server.Client(),
		MaxBytes:   1 << 20,
	}
	results, err := client.SearchText(context.Background(), "The Sandwich King Ontario")
	if err != nil {
		t.Fatalf("SearchText() error = %v", err)
	}
	if gotMethod != http.MethodPost || gotPath != "/v1/places:searchText" {
		t.Errorf("method/path = %s %s", gotMethod, gotPath)
	}
	if gotKey != "test-key" {
		t.Errorf("X-Goog-Api-Key = %q", gotKey)
	}
	if gotUA != "restaurant-pull-test/0.1" {
		t.Errorf("User-Agent = %q", gotUA)
	}
	for _, field := range []string{"places.displayName", "places.formattedAddress", "places.location"} {
		if !strings.Contains(gotFieldMask, field) {
			t.Errorf("field mask = %q, want %q", gotFieldMask, field)
		}
	}
	if gotBody["textQuery"] != "The Sandwich King Ontario" {
		t.Errorf("body textQuery = %v", gotBody["textQuery"])
	}
	if len(results) != 2 {
		t.Fatalf("results = %+v, want 2", results)
	}
	if results[0].Name != "The Sandwich King" ||
		results[0].Address != "1967 Taunton Rd, Clarington, ON L0B 1J0, Canada" ||
		results[0].Latitude != 43.9564486 ||
		results[0].Longitude != -78.7744397 {
		t.Errorf("results[0] = %+v", results[0])
	}
}

func TestClientCachesSearchAndClearCache(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		_, _ = w.Write([]byte(`{"places":[{"displayName":{"text":"The Sandwich King"},"formattedAddress":"1967 Taunton Rd, Clarington, ON L0B 1J0, Canada","location":{"latitude":43.9564486,"longitude":-78.7744397}}]}`))
	}))
	defer server.Close()
	client := NewClient("test-key", "restaurant-pull-test/0.1")
	client.BaseURL = server.URL
	client.HTTPClient = server.Client()
	first, err := client.SearchText(context.Background(), "The Sandwich King Ontario")
	if err != nil || len(first) != 1 {
		t.Fatalf("first SearchText = %+v, %v", first, err)
	}
	second, err := client.SearchText(context.Background(), "  the sandwich king ontario  ")
	if err != nil || len(second) != 1 {
		t.Fatalf("second SearchText = %+v, %v", second, err)
	}
	if calls != 1 {
		t.Errorf("calls = %d, want 1 with cache", calls)
	}
	client.ClearCache()
	if _, err := client.SearchText(context.Background(), "The Sandwich King Ontario"); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Errorf("calls after ClearCache = %d, want 2", calls)
	}
}

func TestClientRequiresAPIKey(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("server should not be called without an API key")
	}))
	defer server.Close()
	client := &Client{BaseURL: server.URL, HTTPClient: server.Client()}
	_, err := client.SearchText(context.Background(), "query")
	if !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("SearchText() error = %v, want ErrNotConfigured", err)
	}
}

func TestClientSearchTextErrors(t *testing.T) {
	t.Run("http error", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "denied", http.StatusForbidden)
		}))
		defer server.Close()
		client := &Client{BaseURL: server.URL, APIKey: "key", HTTPClient: server.Client(), MaxBytes: 1 << 20}
		if _, err := client.SearchText(context.Background(), "query"); err == nil {
			t.Fatal("SearchText() error = nil, want HTTP error")
		}
	})

	t.Run("invalid json", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("{not json"))
		}))
		defer server.Close()
		client := &Client{BaseURL: server.URL, APIKey: "key", HTTPClient: server.Client(), MaxBytes: 1 << 20}
		if _, err := client.SearchText(context.Background(), "query"); err == nil {
			t.Fatal("SearchText() error = nil, want decode error")
		}
	})

	t.Run("empty query", func(t *testing.T) {
		client := &Client{BaseURL: "http://example.invalid", APIKey: "key"}
		if _, err := client.SearchText(context.Background(), "  "); err == nil {
			t.Fatal("SearchText(empty) error = nil, want error")
		}
	})
}
