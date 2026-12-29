// Package places queries an optional Google Places Text Search provider for
// unresolved restaurant name/city candidates.
package places

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/cache"
)

// ErrNotConfigured is returned when the optional Places API key is missing.
var ErrNotConfigured = errors.New("places API key is not configured")

// Place is one text-search result from the places provider.
type Place struct {
	Name      string
	Address   string
	Latitude  float64
	Longitude float64
}

// Searcher queries a places provider by free-text restaurant name/place query.
type Searcher interface {
	SearchText(ctx context.Context, query string) ([]Place, error)
}

// Client calls Google Places API (New) Text Search.
type Client struct {
	BaseURL    string
	APIKey     string
	UserAgent  string
	HTTPClient *http.Client
	MaxBytes   int64
	cache      *cache.Cache[string, []Place]
}

// NewClient creates a Places client with conservative local defaults.
func NewClient(apiKey, userAgent string) *Client {
	return &Client{
		BaseURL:    "https://places.googleapis.com",
		APIKey:     strings.TrimSpace(apiKey),
		UserAgent:  strings.TrimSpace(userAgent),
		HTTPClient: &http.Client{Timeout: 10 * time.Second},
		MaxBytes:   2 << 20,
		cache:      cache.New[string, []Place](256, 10*time.Minute),
	}
}

// ClearCache clears cached Places search results.
func (c *Client) ClearCache() {
	if c != nil {
		c.cache.Clear()
	}
}

// SearchText runs one Places Text Search request. A missing API key returns
// ErrNotConfigured without making a network request.
func (c *Client) SearchText(ctx context.Context, query string) ([]Place, error) {
	if strings.TrimSpace(c.APIKey) == "" {
		return nil, ErrNotConfigured
	}
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, errors.New("places search query is required")
	}
	cacheKey := strings.ToLower(query)
	if cached, ok := c.cache.Get(cacheKey); ok {
		return append([]Place{}, cached...), nil
	}

	baseURL := strings.TrimRight(strings.TrimSpace(c.BaseURL), "/")
	if baseURL == "" {
		baseURL = "https://places.googleapis.com"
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

	body, err := json.Marshal(map[string]any{
		"textQuery":      query,
		"maxResultCount": 5,
		"languageCode":   "en",
	})
	if err != nil {
		return nil, fmt.Errorf("encode places request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/v1/places:searchText", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("build places request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("X-Goog-Api-Key", c.APIKey)
	req.Header.Set("X-Goog-FieldMask", "places.displayName,places.formattedAddress,places.location")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("places request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
		return nil, fmt.Errorf("places provider returned HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read places response: %w", err)
	}
	if int64(len(data)) > maxBytes {
		return nil, errors.New("places response exceeded size limit")
	}

	var decoded struct {
		Places []struct {
			DisplayName struct {
				Text string `json:"text"`
			} `json:"displayName"`
			FormattedAddress string `json:"formattedAddress"`
			Location         struct {
				Latitude  float64 `json:"latitude"`
				Longitude float64 `json:"longitude"`
			} `json:"location"`
		} `json:"places"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return nil, fmt.Errorf("decode places response: %w", err)
	}
	places := make([]Place, 0, len(decoded.Places))
	for _, item := range decoded.Places {
		places = append(places, Place{
			Name:      strings.TrimSpace(item.DisplayName.Text),
			Address:   strings.TrimSpace(item.FormattedAddress),
			Latitude:  item.Location.Latitude,
			Longitude: item.Location.Longitude,
		})
	}
	c.cache.Set(cacheKey, append([]Place{}, places...))
	return places, nil
}
