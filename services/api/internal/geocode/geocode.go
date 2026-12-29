// Package geocode converts addresses into coordinates using OpenStreetMap's
// public Nominatim API (or a compatible endpoint).
package geocode

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/cache"
)

// ErrNoResult means the geocoder returned no matching location.
var ErrNoResult = errors.New("no geocoding result")

// Location is a geocoded coordinate pair.
type Location struct {
	Latitude       float64
	Longitude      float64
	DisplayName    string
	ConciseAddress string
}

// Geocoder converts an address string into coordinates.
type Geocoder interface {
	Geocode(ctx context.Context, address string) (Location, error)
}

// NominatimClient is a small, rate-limited Nominatim HTTP client.
type NominatimClient struct {
	BaseURL     string
	UserAgent   string
	HTTPClient  *http.Client
	MaxBytes    int64
	MinInterval time.Duration

	mu          sync.Mutex
	lastRequest time.Time
	now         func() time.Time
	sleep       func(context.Context, time.Duration) error
	cache       *cache.Cache[string, Location]
}

// NewNominatimClient builds a client with sensible local defaults.
func NewNominatimClient(baseURL, userAgent string) *NominatimClient {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = "https://nominatim.openstreetmap.org"
	}
	if strings.TrimSpace(userAgent) == "" {
		userAgent = "restaurant-pull-local-test-bench/0.1"
	}
	return &NominatimClient{
		BaseURL:     strings.TrimRight(baseURL, "/"),
		UserAgent:   userAgent,
		HTTPClient:  &http.Client{Timeout: 10 * time.Second},
		MaxBytes:    1 << 20,
		MinInterval: time.Second,
		now:         time.Now,
		sleep:       sleepContext,
		cache:       cache.New[string, Location](512, time.Hour),
	}
}

// ClearCache clears cached geocoding results.
func (c *NominatimClient) ClearCache() {
	if c != nil {
		c.cache.Clear()
	}
}

func sleepContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// Geocode resolves an address to a single best location.
func (c *NominatimClient) Geocode(ctx context.Context, address string) (Location, error) {
	address = strings.TrimSpace(address)
	if address == "" {
		return Location{}, errors.New("address is required for geocoding")
	}
	cacheKey := strings.ToLower(address)
	if cached, ok := c.cache.Get(cacheKey); ok {
		return cached, nil
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.MinInterval > 0 && !c.lastRequest.IsZero() && c.sleep != nil && c.now != nil {
		elapsed := c.now().Sub(c.lastRequest)
		if elapsed < c.MinInterval {
			if err := c.sleep(ctx, c.MinInterval-elapsed); err != nil {
				return Location{}, fmt.Errorf("geocoding wait interrupted: %w", err)
			}
		}
	}
	if c.now != nil {
		c.lastRequest = c.now()
	}

	baseURL := strings.TrimRight(c.BaseURL, "/")
	if baseURL == "" {
		baseURL = "https://nominatim.openstreetmap.org"
	}
	client := c.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	maxBytes := c.MaxBytes
	if maxBytes <= 0 {
		maxBytes = 1 << 20
	}
	userAgent := strings.TrimSpace(c.UserAgent)
	if userAgent == "" {
		userAgent = "restaurant-pull-local-test-bench/0.1"
	}

	endpoint := baseURL + "/search?format=jsonv2&limit=1&addressdetails=1&q=" + url.QueryEscape(address)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Location{}, fmt.Errorf("build geocoding request: %w", err)
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return Location{}, fmt.Errorf("geocoding request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return Location{}, fmt.Errorf("geocoder returned HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return Location{}, fmt.Errorf("read geocoder response: %w", err)
	}
	if int64(len(body)) > maxBytes {
		return Location{}, errors.New("geocoder response exceeded size limit")
	}

	var results []struct {
		Lat         string           `json:"lat"`
		Lon         string           `json:"lon"`
		DisplayName string           `json:"display_name"`
		Address     nominatimAddress `json:"address"`
	}
	if err := json.Unmarshal(body, &results); err != nil {
		return Location{}, fmt.Errorf("decode geocoder response: %w", err)
	}
	if len(results) == 0 {
		return Location{}, ErrNoResult
	}

	lat, err := strconv.ParseFloat(results[0].Lat, 64)
	if err != nil {
		return Location{}, fmt.Errorf("invalid geocoder latitude: %w", err)
	}
	lon, err := strconv.ParseFloat(results[0].Lon, 64)
	if err != nil {
		return Location{}, fmt.Errorf("invalid geocoder longitude: %w", err)
	}
	if lat < -90 || lat > 90 || lon < -180 || lon > 180 {
		return Location{}, errors.New("geocoder coordinates out of range")
	}

	displayName := strings.TrimSpace(results[0].DisplayName)
	concise := buildConciseAddress(results[0].Address)
	if concise == "" {
		concise = displayName
	}
	location := Location{
		Latitude:       lat,
		Longitude:      lon,
		DisplayName:    displayName,
		ConciseAddress: concise,
	}
	c.cache.Set(cacheKey, location)
	return location, nil
}

type nominatimAddress struct {
	HouseNumber  string `json:"house_number"`
	Road         string `json:"road"`
	City         string `json:"city"`
	Province     string `json:"province"`
	Town         string `json:"town"`
	Village      string `json:"village"`
	Municipality string `json:"municipality"`
	Hamlet       string `json:"hamlet"`
	State        string `json:"state"`
	Postcode     string `json:"postcode"`
}

// buildConciseAddress returns "house_number road, locality, state postcode".
// It returns "" when street and locality are not both available so the caller
// can fall back to the raw provider display_name.
func buildConciseAddress(address nominatimAddress) string {
	street := strings.TrimSpace(strings.Join(nonEmptyParts(address.HouseNumber, address.Road), " "))
	if street == "" {
		street = strings.TrimSpace(address.Road)
	}
	locality := firstNonEmptyValue(address.City, address.Town, address.Village, address.Municipality, address.Hamlet)
	if street == "" || locality == "" {
		return ""
	}
	region := firstNonEmptyValue(address.State, address.Province)
	regionPostal := strings.TrimSpace(strings.Join(nonEmptyParts(region, address.Postcode), " "))
	parts := []string{street, locality}
	if regionPostal != "" {
		parts = append(parts, regionPostal)
	}
	return strings.Join(parts, ", ")
}

func nonEmptyParts(values ...string) []string {
	parts := make([]string, 0, len(values))
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			parts = append(parts, trimmed)
		}
	}
	return parts
}

func firstNonEmptyValue(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
