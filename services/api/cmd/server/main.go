package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/fixtures"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/geocode"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/httpapi"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/instagram"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/places"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/store"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/website"
)

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP listen address")
	fixturesDir := flag.String("fixtures", "../../fixtures", "fixture root directory containing scenarios/ and assets/")
	dataFile := flag.String("data", "data/submissions.json", "submission JSON persistence path")
	instagramUserAgent := flag.String(
		"instagram-user-agent",
		envOrDefault("INSTAGRAM_USER_AGENT", "restaurant-pull-local-test-bench/0.1"),
		"User-Agent used when fetching Instagram embed pages",
	)
	nominatimURL := flag.String(
		"nominatim-url",
		envOrDefault("NOMINATIM_URL", "https://nominatim.openstreetmap.org"),
		"base URL for Nominatim geocoding",
	)
	nominatimUserAgent := flag.String(
		"nominatim-user-agent",
		envOrDefault("NOMINATIM_USER_AGENT", "restaurant-pull-local-test-bench/0.1"),
		"User-Agent used for Nominatim geocoding requests",
	)
	webUserAgent := flag.String(
		"web-user-agent",
		envOrDefault("WEB_USER_AGENT", "restaurant-pull-local-test-bench/0.1"),
		"User-Agent used for external website and profile fetches",
	)
	googlePlacesAPIKey := flag.String(
		"google-places-api-key",
		envOrDefault("GOOGLE_PLACES_API_KEY", ""),
		"optional Google Places API key for unresolved restaurant name/city fallback",
	)
	flag.Parse()

	catalog, err := fixtures.Load(*fixturesDir)
	if err != nil {
		log.Fatalf("load fixtures: %v", err)
	}
	st, err := store.New(*dataFile)
	if err != nil {
		log.Fatalf("open submission store: %v", err)
	}

	fetcher := instagram.NewEmbedFetcher(*instagramUserAgent)
	profileFetcher := instagram.NewProfileClient(*instagramUserAgent)
	websiteFetcher := website.NewClient(*webUserAgent)
	geocoder := geocode.NewNominatimClient(*nominatimURL, *nominatimUserAgent)
	apiOptions := []httpapi.Option{
		httpapi.WithFetcher(fetcher),
		httpapi.WithProfileFetcher(profileFetcher),
		httpapi.WithWebsiteFetcher(websiteFetcher),
		httpapi.WithGeocoder(geocoder),
	}
	if *googlePlacesAPIKey != "" {
		apiOptions = append(apiOptions, httpapi.WithPlacesSearcher(places.NewClient(*googlePlacesAPIKey, *webUserAgent)))
		log.Printf("Optional Google Places fallback enabled for unresolved name/city candidates")
	}
	server := &http.Server{
		Addr:              *addr,
		Handler:           httpapi.NewHandler(httpapi.New(catalog, st, apiOptions...)),
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		log.Printf("Restaurant Pull API listening on http://%s (fixtures=%s data=%s)", *addr, *fixturesDir, *dataFile)
		errCh <- server.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server error: %v", err)
		}
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("shutdown error: %v", err)
		}
	}
}
