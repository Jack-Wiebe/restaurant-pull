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
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/httpapi"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/store"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP listen address")
	fixturesDir := flag.String("fixtures", "../../fixtures", "fixture root directory containing scenarios/ and assets/")
	dataFile := flag.String("data", "data/submissions.json", "submission JSON persistence path")
	flag.Parse()

	catalog, err := fixtures.Load(*fixturesDir)
	if err != nil {
		log.Fatalf("load fixtures: %v", err)
	}
	st, err := store.New(*dataFile)
	if err != nil {
		log.Fatalf("open submission store: %v", err)
	}

	server := &http.Server{
		Addr:              *addr,
		Handler:           httpapi.NewHandler(httpapi.New(catalog, st)),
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
