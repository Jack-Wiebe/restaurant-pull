package realflow

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/api"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/geocode"
)

type fakeFetcher struct {
	caption string
	err     error
	called  bool
	gotURL  string
}

func (f *fakeFetcher) FetchCaption(_ context.Context, rawURL string) (string, error) {
	f.called = true
	f.gotURL = rawURL
	return f.caption, f.err
}

type fakeGeocoder struct {
	location geocode.Location
	err      error
	called   bool
	gotAddr  string
}

func (g *fakeGeocoder) Geocode(_ context.Context, address string) (geocode.Location, error) {
	g.called = true
	g.gotAddr = address
	return g.location, g.err
}

func strPtr(v string) *string { return &v }

func TestRunFetchesCaptionExtractsAndGeocodesRealShare(t *testing.T) {
	caption := "Lunch at Joe's Pizza, 7 Carmine St, New York, NY 10014"
	fetcher := &fakeFetcher{caption: caption}
	geocoder := &fakeGeocoder{location: geocode.Location{Latitude: 40.730556, Longitude: -74.00249, DisplayName: "Joe's Pizza"}}

	output, err := Run(context.Background(), Input{
		Payload: api.SharePayload{Url: strPtr("https://instagram.com/reel/AbC_1/?igsh=x")},
	}, fetcher, geocoder)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if !fetcher.called || fetcher.gotURL != "https://www.instagram.com/reel/AbC_1/" {
		t.Errorf("fetcher called=%v gotURL=%q", fetcher.called, fetcher.gotURL)
	}
	if !geocoder.called || geocoder.gotAddr != "7 Carmine St, New York, NY 10014" {
		t.Errorf("geocoder called=%v gotAddr=%q", geocoder.called, geocoder.gotAddr)
	}

	if output.Status != api.SubmissionStatusResolved || output.Mode != api.SubmissionModeReal {
		t.Errorf("status/mode = %q/%q", output.Status, output.Mode)
	}
	if output.Payload.Url == nil || *output.Payload.Url != "https://www.instagram.com/reel/AbC_1/" {
		t.Errorf("payload URL = %v", output.Payload.Url)
	}
	if output.Payload.Text == nil || *output.Payload.Text != caption {
		t.Errorf("payload text = %v", output.Payload.Text)
	}
	if !reflect.DeepEqual(output.EvidenceProfile, []api.EvidenceType{api.EvidenceTypeCaption}) {
		t.Errorf("evidence profile = %v", output.EvidenceProfile)
	}
	if output.Extraction == nil {
		t.Fatal("extraction is nil")
	}
	wantExtraction := api.ExtractionResult{
		RestaurantName:   "Joe's Pizza",
		Address:          "7 Carmine St, New York, NY 10014",
		EvidenceTypeUsed: api.EvidenceTypeCaption,
		Source:           api.ProvenanceReal,
	}
	if *output.Extraction != wantExtraction {
		t.Errorf("extraction = %+v, want %+v", *output.Extraction, wantExtraction)
	}
	if output.Pin == nil || output.Pin.Label != "Joe's Pizza" || output.Pin.Latitude != 40.730556 || output.Pin.Longitude != -74.00249 {
		t.Errorf("pin = %+v", output.Pin)
	}

	wantStages := []api.StageName{
		api.Capture, api.FetchCaption, api.ClassifyEvidence, api.ExtractCandidate,
		api.ResolveRestaurant, api.Geocode, api.CreatePin,
	}
	if len(output.Stages) != len(wantStages) {
		t.Fatalf("stage count = %d, want %d", len(output.Stages), len(wantStages))
	}
	for i, stage := range output.Stages {
		if stage.Name != wantStages[i] {
			t.Errorf("stage[%d] = %q, want %q", i, stage.Name, wantStages[i])
		}
		if stage.Status != api.StageStatusSucceeded {
			t.Errorf("stage[%d] %q status = %q", i, stage.Name, stage.Status)
		}
		if stage.Source != api.ProvenanceReal {
			t.Errorf("stage[%d] %q source = %q, want real", i, stage.Name, stage.Source)
		}
	}
}

func TestRunUsesManualCaptionWithoutFetching(t *testing.T) {
	fetcher := &fakeFetcher{err: errors.New("should not be called")}
	geocoder := &fakeGeocoder{location: geocode.Location{Latitude: 43.65, Longitude: -79.38}}
	manual := "  Dinner at Pai Northern Thai Kitchen, 18 Duncan St, Toronto, ON M5H 3G8  "

	output, err := Run(context.Background(), Input{
		Payload: api.SharePayload{Url: strPtr("https://www.instagram.com/p/Manual1/"), Text: &manual},
	}, fetcher, geocoder)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if fetcher.called {
		t.Error("fetcher was called for a manual caption")
	}
	if output.Status != api.SubmissionStatusResolved || output.Extraction == nil || output.Pin == nil {
		t.Fatalf("unexpected output: status=%q extraction=%v pin=%v", output.Status, output.Extraction, output.Pin)
	}
	if output.Extraction.RestaurantName != "Pai Northern Thai Kitchen" {
		t.Errorf("restaurantName = %q", output.Extraction.RestaurantName)
	}
	if output.Payload.Text == nil || *output.Payload.Text != strings.TrimSpace(manual) {
		t.Errorf("payload text = %v", output.Payload.Text)
	}
	if len(output.Stages) < 2 || output.Stages[1].Name != api.FetchCaption || output.Stages[1].Status != api.StageStatusSkipped {
		t.Errorf("fetch stage = %+v, want skipped fetch_caption", output.Stages)
	}
	if output.Stages[1].Source != api.ProvenanceReal {
		t.Errorf("fetch stage source = %q, want real", output.Stages[1].Source)
	}
	if !strings.Contains(strings.ToLower(output.Stages[1].Summary), "manual") {
		t.Errorf("fetch stage summary = %q", output.Stages[1].Summary)
	}
}

func TestRunFetchFailureReturnsFetchError(t *testing.T) {
	fetcher := &fakeFetcher{err: errors.New("blocked")}
	geocoder := &fakeGeocoder{}

	_, err := Run(context.Background(), Input{
		Payload: api.SharePayload{Url: strPtr("https://www.instagram.com/p/AbC123/")},
	}, fetcher, geocoder)
	if err == nil {
		t.Fatal("Run() error = nil, want fetch error")
	}
	var fetchErr *FetchError
	if !errors.As(err, &fetchErr) {
		t.Fatalf("error = %T, want *FetchError", err)
	}
	if fetchErr.Error() == "" || !strings.Contains(strings.ToLower(fetchErr.Error()), "caption") {
		t.Errorf("fetch error message = %q", fetchErr.Error())
	}
	if geocoder.called {
		t.Error("geocoder should not be called when fetch fails")
	}
}

func TestRunValidationErrors(t *testing.T) {
	tests := []struct {
		name     string
		payload  api.SharePayload
		wantCode string
	}{
		{
			name:     "missing URL",
			payload:  api.SharePayload{Text: strPtr("caption")},
			wantCode: "invalid_payload",
		},
		{
			name:     "non-instagram URL",
			payload:  api.SharePayload{Url: strPtr("https://example.com/p/ABC/")},
			wantCode: "unsupported_url",
		},
		{
			name:     "profile URL",
			payload:  api.SharePayload{Url: strPtr("https://www.instagram.com/someone/")},
			wantCode: "unsupported_url",
		},
		{
			name: "media not supported yet",
			payload: api.SharePayload{
				Url:   strPtr("https://www.instagram.com/p/ABC/"),
				Media: &[]api.MediaRef{{Kind: api.MediaKindImage, FixtureAssetId: "storefront.png"}},
			},
			wantCode: "invalid_payload",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fetcher := &fakeFetcher{caption: "Lunch at Joe's Pizza, 7 Carmine St, New York, NY 10014"}
			geocoder := &fakeGeocoder{location: geocode.Location{Latitude: 40.7, Longitude: -74}}
			_, err := Run(context.Background(), Input{Payload: tt.payload}, fetcher, geocoder)
			if err == nil {
				t.Fatal("Run() error = nil, want validation error")
			}
			var validationErr *ValidationError
			if !errors.As(err, &validationErr) {
				t.Fatalf("error = %T, want *ValidationError", err)
			}
			if validationErr.Code != tt.wantCode {
				t.Errorf("code = %q, want %q", validationErr.Code, tt.wantCode)
			}
			if fetcher.called || geocoder.called {
				t.Error("external calls should not run on validation failure")
			}
		})
	}
}

func TestRunExtractionFailureStoresFailedState(t *testing.T) {
	fetcher := &fakeFetcher{caption: "Lunch at Joe's Pizza — no address here"}
	geocoder := &fakeGeocoder{location: geocode.Location{Latitude: 40.7, Longitude: -74}}

	output, err := Run(context.Background(), Input{
		Payload: api.SharePayload{Url: strPtr("https://www.instagram.com/p/NoAddr/")},
	}, fetcher, geocoder)
	if err != nil {
		t.Fatalf("Run() error = %v, want stored failed output", err)
	}
	if output.Status != api.SubmissionStatusFailed || output.Mode != api.SubmissionModeReal {
		t.Errorf("status/mode = %q/%q, want failed/real", output.Status, output.Mode)
	}
	if output.Extraction != nil || output.Pin != nil {
		t.Errorf("extraction/pin = %v/%v, want nil", output.Extraction, output.Pin)
	}
	if geocoder.called {
		t.Error("geocoder should not be called when extraction fails")
	}
	last := output.Stages[len(output.Stages)-1]
	if last.Name != api.CreatePin || last.Status != api.StageStatusSkipped || last.Source != api.ProvenanceReal {
		t.Errorf("last stage = %+v, want skipped real create_pin", last)
	}
	foundFailed := false
	for _, stage := range output.Stages {
		if stage.Name == api.ExtractCandidate && stage.Status == api.StageStatusFailed && stage.Source == api.ProvenanceReal {
			foundFailed = true
		}
	}
	if !foundFailed {
		t.Errorf("extract_candidate stage not marked failed real: %+v", output.Stages)
	}
}

func TestRunGeocodeFailureKeepsExtractionButNoPin(t *testing.T) {
	fetcher := &fakeFetcher{caption: "Lunch at Joe's Pizza, 7 Carmine St, New York, NY 10014"}
	geocoder := &fakeGeocoder{err: geocode.ErrNoResult}

	output, err := Run(context.Background(), Input{
		Payload: api.SharePayload{Url: strPtr("https://www.instagram.com/p/GeoFail/")},
	}, fetcher, geocoder)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if output.Status != api.SubmissionStatusFailed {
		t.Errorf("status = %q, want failed", output.Status)
	}
	if output.Extraction == nil || output.Extraction.RestaurantName != "Joe's Pizza" {
		t.Errorf("extraction = %+v, want Joe's Pizza", output.Extraction)
	}
	if output.Pin != nil {
		t.Errorf("pin = %+v, want nil", output.Pin)
	}
	if output.Mode != api.SubmissionModeReal {
		t.Errorf("mode = %q, want real", output.Mode)
	}
	foundGeocodeFailed := false
	for _, stage := range output.Stages {
		if stage.Name == api.Geocode && stage.Status == api.StageStatusFailed && stage.Source == api.ProvenanceReal {
			foundGeocodeFailed = true
		}
		if stage.Name == api.CreatePin && stage.Status != api.StageStatusSkipped {
			t.Errorf("create_pin status = %q, want skipped", stage.Status)
		}
	}
	if !foundGeocodeFailed {
		t.Errorf("geocode failed stage not found: %+v", output.Stages)
	}
}
