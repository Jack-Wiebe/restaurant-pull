package geocode

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNominatimGeocodeSuccessAndHeaders(t *testing.T) {
	var gotPath, gotQuery, gotFormat, gotLimit, gotAddressDetails, gotUA string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.Query().Get("q")
		gotFormat = r.URL.Query().Get("format")
		gotLimit = r.URL.Query().Get("limit")
		gotAddressDetails = r.URL.Query().Get("addressdetails")
		gotUA = r.Header.Get("User-Agent")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"lat":"40.730556","lon":"-74.002490","display_name":"Joe's, 7, Carmine Street, Greenwich Village, New York, New York, 10014, United States","address":{"house_number":"7","road":"Carmine Street","city":"New York","state":"New York","postcode":"10014"}}]`))
	}))
	defer server.Close()

	client := NewNominatimClient(server.URL, "restaurant-pull-test/0.1")
	client.HTTPClient = server.Client()

	location, err := client.Geocode(context.Background(), "7 Carmine St, New York, NY 10014")
	if err != nil {
		t.Fatalf("Geocode() error = %v", err)
	}
	if location.Latitude != 40.730556 || location.Longitude != -74.00249 {
		t.Errorf("location = %+v", location)
	}
	if location.DisplayName != "Joe's, 7, Carmine Street, Greenwich Village, New York, New York, 10014, United States" {
		t.Errorf("DisplayName = %q", location.DisplayName)
	}
	if location.ConciseAddress != "7 Carmine Street, New York, New York 10014" {
		t.Errorf("ConciseAddress = %q", location.ConciseAddress)
	}
	if gotPath != "/search" {
		t.Errorf("path = %q, want /search", gotPath)
	}
	if gotQuery != "7 Carmine St, New York, NY 10014" {
		t.Errorf("q = %q", gotQuery)
	}
	if gotFormat != "jsonv2" || gotLimit != "1" {
		t.Errorf("format/limit = %q/%q", gotFormat, gotLimit)
	}
	if gotAddressDetails != "1" {
		t.Errorf("addressdetails = %q, want 1", gotAddressDetails)
	}
	if gotUA != "restaurant-pull-test/0.1" {
		t.Errorf("User-Agent = %q", gotUA)
	}
}

func TestNominatimGeocodeErrors(t *testing.T) {
	tests := []struct {
		name     string
		handler  http.HandlerFunc
		maxBytes int64
		wantNo   bool
	}{
		{
			name: "no result",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(`[]`))
			},
			wantNo: true,
		},
		{
			name: "http error",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				http.Error(w, "rate limited", http.StatusTooManyRequests)
			},
		},
		{
			name: "malformed json",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(`not json`))
			},
		},
		{
			name: "invalid coordinates",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(`[{"lat":"not-a-lat","lon":"10","display_name":"bad"}]`))
			},
		},
		{
			name: "out of range coordinates",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(`[{"lat":"95","lon":"10","display_name":"bad"}]`))
			},
		},
		{
			name: "oversized body",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(strings.Repeat("a", 64)))
			},
			maxBytes: 20,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(tt.handler)
			defer server.Close()
			client := NewNominatimClient(server.URL, "test-ua")
			client.HTTPClient = server.Client()
			if tt.maxBytes > 0 {
				client.MaxBytes = tt.maxBytes
			}
			_, err := client.Geocode(context.Background(), "7 Carmine St")
			if err == nil {
				t.Fatal("Geocode() error = nil, want error")
			}
			if tt.wantNo && !errors.Is(err, ErrNoResult) {
				t.Errorf("error = %v, want ErrNoResult", err)
			}
		})
	}
}

func TestNominatimGeocodeEmptyAddress(t *testing.T) {
	client := NewNominatimClient("", "")
	if _, err := client.Geocode(context.Background(), "   "); err == nil {
		t.Fatal("Geocode(blank) error = nil, want error")
	}
}

func TestNominatimRateLimiter(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[{"lat":"40.7","lon":"-74.0","display_name":"NYC"}]`))
	}))
	defer server.Close()

	client := NewNominatimClient(server.URL, "test-ua")
	client.HTTPClient = server.Client()
	client.MinInterval = time.Second

	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	var sleeps []time.Duration
	client.now = func() time.Time { return now }
	client.sleep = func(ctx context.Context, d time.Duration) error {
		sleeps = append(sleeps, d)
		now = now.Add(d)
		return nil
	}

	if _, err := client.Geocode(context.Background(), "one"); err != nil {
		t.Fatal(err)
	}
	if len(sleeps) != 0 {
		t.Fatalf("first call slept: %v", sleeps)
	}
	if _, err := client.Geocode(context.Background(), "two"); err != nil {
		t.Fatal(err)
	}
	if len(sleeps) != 1 || sleeps[0] != time.Second {
		t.Errorf("sleeps = %v, want [1s]", sleeps)
	}
}

func TestNewNominatimClientDefaults(t *testing.T) {
	client := NewNominatimClient("", "")
	if client.BaseURL != "https://nominatim.openstreetmap.org" {
		t.Errorf("BaseURL = %q", client.BaseURL)
	}
	if client.UserAgent == "" {
		t.Error("UserAgent is empty")
	}
	if client.HTTPClient == nil || client.HTTPClient.Timeout == 0 {
		t.Error("HTTPClient missing or no timeout")
	}
	if client.MaxBytes <= 0 {
		t.Error("MaxBytes must be positive")
	}
	if client.MinInterval != time.Second {
		t.Errorf("MinInterval = %v, want 1s", client.MinInterval)
	}
}

func TestNominatimConciseAddressTownFallback(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[{"lat":"43.6552526","lon":"-79.4130886","display_name":"J's, 577, College Street, Toronto, Ontario, M6G 1B2, Canada","address":{"house_number":"577","road":"College Street","town":"Toronto","province":"Ontario","postcode":"M6G 1B2"}}]`))
	}))
	defer server.Close()
	client := NewNominatimClient(server.URL, "test")
	client.HTTPClient = server.Client()
	location, err := client.Geocode(context.Background(), "577 College St Toronto")
	if err != nil {
		t.Fatal(err)
	}
	if location.ConciseAddress != "577 College Street, Toronto, Ontario M6G 1B2" {
		t.Errorf("ConciseAddress = %q, want concise Toronto address", location.ConciseAddress)
	}
}

func TestNominatimCachesGeocodeAndClearCache(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		_, _ = w.Write([]byte(`[{"lat":"43.65","lon":"-79.38","display_name":"Some Place, 99 King St W, Toronto, ON"}]`))
	}))
	defer server.Close()
	client := NewNominatimClient(server.URL, "test")
	client.HTTPClient = server.Client()
	client.MinInterval = 0
	first, err := client.Geocode(context.Background(), "Some Place Toronto")
	if err != nil {
		t.Fatal(err)
	}
	second, err := client.Geocode(context.Background(), "  some place toronto  ")
	if err != nil {
		t.Fatal(err)
	}
	if first.Latitude != second.Latitude || calls != 1 {
		t.Errorf("cache miss or mismatch: first=%+v second=%+v calls=%d", first, second, calls)
	}
	client.ClearCache()
	if _, err := client.Geocode(context.Background(), "Some Place Toronto"); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Errorf("calls after ClearCache = %d, want 2", calls)
	}
}

func TestNominatimConciseAddressFallsBackToDisplayName(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[{"lat":"43.65","lon":"-79.38","display_name":"Some Place, 99 King St W, Toronto, ON"}]`))
	}))
	defer server.Close()
	client := NewNominatimClient(server.URL, "test")
	client.HTTPClient = server.Client()
	location, err := client.Geocode(context.Background(), "Some Place Toronto")
	if err != nil {
		t.Fatal(err)
	}
	if location.ConciseAddress != "Some Place, 99 King St W, Toronto, ON" {
		t.Errorf("ConciseAddress = %q, want display_name fallback", location.ConciseAddress)
	}
	if location.DisplayName != "Some Place, 99 King St W, Toronto, ON" {
		t.Errorf("DisplayName = %q", location.DisplayName)
	}
}
