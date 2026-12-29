package realflow

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/api"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/geocode"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/instagram"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/places"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/website"
)

type fakeFetcher struct {
	caption string
	author  string
	err     error
	called  bool
	gotURL  string
}

func (f *fakeFetcher) FetchPost(_ context.Context, rawURL string) (instagram.PostContent, error) {
	f.called = true
	f.gotURL = rawURL
	return instagram.PostContent{Caption: f.caption, AuthorHandle: f.author}, f.err
}

type fakeGeocoder struct {
	location geocode.Location
	err      error
	handler  func(query string) (geocode.Location, error)
	called   bool
	queries  []string
}

type fakePlacesSearcher struct {
	mu            sync.Mutex
	handler       func(query string) ([]places.Place, error)
	calls         []string
	delay         time.Duration
	active        int
	maxConcurrent int
}

func (f *fakePlacesSearcher) SearchText(_ context.Context, query string) ([]places.Place, error) {
	f.mu.Lock()
	f.calls = append(f.calls, query)
	f.active++
	if f.active > f.maxConcurrent {
		f.maxConcurrent = f.active
	}
	handler := f.handler
	delay := f.delay
	f.mu.Unlock()
	if delay > 0 {
		time.Sleep(delay)
	}
	var results []places.Place
	var err error
	if handler != nil {
		results, err = handler(query)
	}
	f.mu.Lock()
	f.active--
	f.mu.Unlock()
	return results, err
}

func (g *fakeGeocoder) Geocode(_ context.Context, query string) (geocode.Location, error) {
	g.called = true
	g.queries = append(g.queries, query)
	if g.handler != nil {
		return g.handler(query)
	}
	return g.location, g.err
}

type fakeProfileFetcher struct {
	mu            sync.Mutex
	profile       instagram.Profile
	profiles      map[string]instagram.Profile
	err           error
	called        bool
	handles       []string
	delay         time.Duration
	active        int
	maxConcurrent int
}

func (f *fakeProfileFetcher) FetchProfile(_ context.Context, handle string) (instagram.Profile, error) {
	f.mu.Lock()
	f.called = true
	f.handles = append(f.handles, handle)
	f.active++
	if f.active > f.maxConcurrent {
		f.maxConcurrent = f.active
	}
	var profile instagram.Profile
	var err error
	if f.profiles != nil {
		if found, ok := f.profiles[handle]; ok {
			profile = found
		} else if f.err != nil {
			err = f.err
		} else {
			err = errors.New("profile not found")
		}
	} else if f.err != nil {
		err = f.err
	} else {
		profile = f.profile
	}
	delay := f.delay
	f.mu.Unlock()
	if delay > 0 {
		time.Sleep(delay)
	}
	f.mu.Lock()
	f.active--
	f.mu.Unlock()
	return profile, err
}

type fakeWebsiteFetcher struct {
	mu            sync.Mutex
	page          website.Page
	pages         map[string]website.Page
	err           error
	called        bool
	urls          []string
	delay         time.Duration
	active        int
	maxConcurrent int
}

func (f *fakeWebsiteFetcher) FetchPage(_ context.Context, rawURL string) (website.Page, error) {
	f.mu.Lock()
	f.called = true
	f.urls = append(f.urls, rawURL)
	f.active++
	if f.active > f.maxConcurrent {
		f.maxConcurrent = f.active
	}
	var page website.Page
	var err error
	if f.pages != nil {
		if found, ok := f.pages[rawURL]; ok {
			page = found
		} else if f.err != nil {
			err = f.err
		} else {
			err = errors.New("page not found")
		}
	} else if f.err != nil {
		err = f.err
	} else {
		page = f.page
	}
	delay := f.delay
	f.mu.Unlock()
	if delay > 0 {
		time.Sleep(delay)
	}
	f.mu.Lock()
	f.active--
	f.mu.Unlock()
	return page, err
}

func strPtr(v string) *string { return &v }

func TestRunFetchesCaptionExtractsAndGeocodesRealShare(t *testing.T) {
	caption := "Lunch at Joe's Pizza, 7 Carmine St, New York, NY 10014"
	fetcher := &fakeFetcher{caption: caption}
	geocoder := &fakeGeocoder{location: geocode.Location{Latitude: 40.730556, Longitude: -74.00249, DisplayName: "Joe's, 7, Carmine Street, New York, NY 10014", ConciseAddress: "7 Carmine Street, New York, New York 10014"}}

	output, err := Run(context.Background(), Input{
		Payload: api.SharePayload{Url: strPtr("https://instagram.com/reel/AbC_1/?igsh=x")},
	}, Deps{Fetcher: fetcher, Geocoder: geocoder})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if !fetcher.called || fetcher.gotURL != "https://www.instagram.com/reel/AbC_1/" {
		t.Errorf("fetcher called=%v gotURL=%q", fetcher.called, fetcher.gotURL)
	}
	if !geocoder.called || len(geocoder.queries) != 1 || geocoder.queries[0] != "7 Carmine St, New York, NY 10014" {
		t.Errorf("geocoder queries = %v", geocoder.queries)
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
	if len(output.Extractions) != 1 {
		t.Fatalf("extractions = %+v, want 1", output.Extractions)
	}
	wantExtraction := api.ExtractionResult{
		RestaurantName:   "Joe's Pizza",
		Address:          "7 Carmine St, New York, NY 10014",
		EvidenceTypeUsed: api.EvidenceTypeCaption,
		Source:           api.ProvenanceReal,
	}
	if output.Extractions[0] != wantExtraction {
		t.Errorf("extraction = %+v, want %+v", output.Extractions[0], wantExtraction)
	}
	if len(output.Pins) != 1 || output.Pins[0].Label != "Joe's Pizza" || output.Pins[0].Latitude != 40.730556 {
		t.Errorf("pins = %+v", output.Pins)
	}

	wantStages := []api.StageName{
		api.Capture, api.FetchCaption, api.ClassifyEvidence, api.ExtractCandidate,
		api.FetchProfile, api.FetchWebsite, api.SearchNameCity,
		api.ResolveRestaurant, api.Geocode, api.CreatePin,
	}
	assertStageNames(t, output.Stages, wantStages)
	for i, stage := range output.Stages {
		if stage.Source != api.ProvenanceReal {
			t.Errorf("stage[%d] %q source = %q, want real", i, stage.Name, stage.Source)
		}
		wantStatus := api.StageStatusSucceeded
		if stage.Name == api.FetchProfile || stage.Name == api.FetchWebsite || stage.Name == api.SearchNameCity {
			wantStatus = api.StageStatusSkipped
		}
		if stage.Status != wantStatus {
			t.Errorf("stage[%d] %q status = %q, want %q", i, stage.Name, stage.Status, wantStatus)
		}
	}
}

func TestRunUsesManualCaptionWithoutFetching(t *testing.T) {
	fetcher := &fakeFetcher{err: errors.New("should not be called")}
	geocoder := &fakeGeocoder{location: geocode.Location{Latitude: 43.65, Longitude: -79.38}}
	manual := "  Dinner at Pai Northern Thai Kitchen, 18 Duncan St, Toronto, ON M5H 3G8  "

	output, err := Run(context.Background(), Input{
		Payload: api.SharePayload{Url: strPtr("https://www.instagram.com/p/Manual1/"), Text: &manual},
	}, Deps{Fetcher: fetcher, Geocoder: geocoder})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if fetcher.called {
		t.Error("fetcher was called for a manual caption")
	}
	if output.Status != api.SubmissionStatusResolved || len(output.Extractions) != 1 || len(output.Pins) != 1 {
		t.Fatalf("unexpected output: status=%q extractions=%v pins=%v", output.Status, output.Extractions, output.Pins)
	}
	if output.Extractions[0].RestaurantName != "Pai Northern Thai Kitchen" {
		t.Errorf("restaurantName = %q", output.Extractions[0].RestaurantName)
	}
	if output.Payload.Text == nil || *output.Payload.Text != strings.TrimSpace(manual) {
		t.Errorf("payload text = %v", output.Payload.Text)
	}
	if len(output.Stages) < 2 || output.Stages[1].Name != api.FetchCaption || output.Stages[1].Status != api.StageStatusSkipped {
		t.Errorf("fetch stage = %+v, want skipped fetch_caption", output.Stages)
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
	}, Deps{Fetcher: fetcher, Geocoder: geocoder})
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

func TestRunProfileURLSkipsCaptionFetchAndResolvesProfileDirectly(t *testing.T) {
	fetcher := &fakeFetcher{err: errors.New("caption fetcher should not be called for profile URL")}
	profileFetcher := &fakeProfileFetcher{profile: instagram.Profile{
		Handle:   "lambosdeli",
		FullName: "Lambo’s Deli",
		Bio:      "From our deli to your belly\n📍 176 Bellwoods Ave.\nToronto, ON",
	}}
	geocoder := &fakeGeocoder{handler: func(query string) (geocode.Location, error) {
		if strings.Contains(strings.ToLower(query), "176 bellwoods") {
			return geocode.Location{
				Latitude:       43.6471,
				Longitude:      -79.4146,
				DisplayName:    "Lambo’s Deli & Grocery, 176, Bellwoods Avenue, Toronto, Ontario, M6J 2K6, Canada",
				ConciseAddress: "176 Bellwoods Avenue, Toronto, Ontario M6J 2K6",
			}, nil
		}
		return geocode.Location{}, geocode.ErrNoResult
	}}

	output, err := Run(context.Background(), Input{
		Payload: api.SharePayload{Url: strPtr("https://www.instagram.com/LamboSDeli/?hl=en")},
	}, Deps{Fetcher: fetcher, ProfileFetcher: profileFetcher, Geocoder: geocoder})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if fetcher.called {
		t.Error("caption fetcher was called for a direct profile URL")
	}
	if !profileFetcher.called || len(profileFetcher.handles) != 1 || profileFetcher.handles[0] != "lambosdeli" {
		t.Errorf("profile fetcher handles = %v, want [lambosdeli]", profileFetcher.handles)
	}
	if output.Status != api.SubmissionStatusResolved || len(output.Extractions) != 1 || len(output.Pins) != 1 {
		t.Fatalf("status/extractions/pins = %q/%d/%d, want resolved/1/1: extractions=%+v stages=%+v", output.Status, len(output.Extractions), len(output.Pins), output.Extractions, output.Stages)
	}
	if output.Payload.Url == nil || *output.Payload.Url != "https://www.instagram.com/lambosdeli/" {
		t.Errorf("payload URL = %v, want canonical profile URL", output.Payload.Url)
	}
	if output.Payload.Text != nil {
		t.Errorf("payload text = %v, want nil without manual caption", output.Payload.Text)
	}
	if output.Extractions[0].RestaurantName != "Lambo’s Deli" ||
		output.Extractions[0].Address != "176 Bellwoods Avenue, Toronto, Ontario M6J 2K6" ||
		output.Extractions[0].EvidenceTypeUsed != api.EvidenceTypeLinkedProfile {
		t.Errorf("extraction = %+v", output.Extractions[0])
	}
	if stageStatus(output.Stages, api.FetchCaption) != api.StageStatusSkipped {
		t.Errorf("fetch_caption should be skipped for profile URL: %+v", output.Stages)
	}
	if stageStatus(output.Stages, api.ExtractCandidate) != api.StageStatusSkipped {
		t.Errorf("extract_candidate should be skipped for profile URL: %+v", output.Stages)
	}
	if stageStatus(output.Stages, api.FetchProfile) != api.StageStatusSucceeded {
		t.Errorf("fetch_profile should succeed: %+v", output.Stages)
	}
	var classifySummary string
	for _, stage := range output.Stages {
		if stage.Name == api.ClassifyEvidence {
			classifySummary = stage.Summary
		}
	}
	if !strings.Contains(classifySummary, "1 restaurant candidate(s): @lambosdeli") {
		t.Errorf("classify_evidence summary = %q, want @lambosdeli profile candidate", classifySummary)
	}
	if !strings.Contains(classifySummary, "linked_profile") {
		t.Errorf("classify_evidence summary = %q, want linked_profile evidence", classifySummary)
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
			name:     "reserved profile path",
			payload:  api.SharePayload{Url: strPtr("https://www.instagram.com/explore/")},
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
			_, err := Run(context.Background(), Input{Payload: tt.payload}, Deps{Fetcher: fetcher, Geocoder: geocoder})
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

func TestRunCaptionMultipleRestaurants(t *testing.T) {
	captionText := "Lunch at Joe's Pizza, 7 Carmine St, New York, NY 10014, then Via Carota, 51 Grove St, New York, NY 10014 for dinner."
	geocoder := &fakeGeocoder{handler: func(query string) (geocode.Location, error) {
		switch {
		case strings.Contains(query, "Carmine"):
			return geocode.Location{Latitude: 40.730556, Longitude: -74.00249, ConciseAddress: "7 Carmine Street, New York, New York 10014"}, nil
		case strings.Contains(query, "Grove"):
			return geocode.Location{Latitude: 40.73163, Longitude: -74.00474, ConciseAddress: "51 Grove Street, New York, New York 10014"}, nil
		}
		return geocode.Location{}, geocode.ErrNoResult
	}}

	output, err := Run(context.Background(), Input{
		Payload: api.SharePayload{
			Url:  strPtr("https://www.instagram.com/p/MultiCaption/"),
			Text: &captionText,
		},
	}, Deps{Fetcher: &fakeFetcher{}, Geocoder: geocoder})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if output.Status != api.SubmissionStatusResolved || len(output.Extractions) != 2 || len(output.Pins) != 2 {
		t.Fatalf("status/extractions/pins = %q/%d/%d", output.Status, len(output.Extractions), len(output.Pins))
	}
	if output.Extractions[0].RestaurantName != "Joe's Pizza" || output.Extractions[1].RestaurantName != "Via Carota" {
		t.Errorf("extractions = %+v", output.Extractions)
	}
	if len(geocoder.queries) != 2 {
		t.Errorf("geocode calls = %d, want 2 (%v)", len(geocoder.queries), geocoder.queries)
	}
	if output.Pins[0].Label != "Joe's Pizza" || output.Pins[1].Label != "Via Carota" {
		t.Errorf("pins = %+v", output.Pins)
	}
	if stageStatus(output.Stages, api.ExtractCandidate) != api.StageStatusSucceeded {
		t.Errorf("extract_candidate not succeeded: %+v", output.Stages)
	}
}

func TestRunCaptionPartialGeocodeFailure(t *testing.T) {
	captionText := "Lunch at Joe's Pizza, 7 Carmine St, New York, NY 10014, then Via Carota, 51 Grove St, New York, NY 10014 for dinner."
	geocoder := &fakeGeocoder{handler: func(query string) (geocode.Location, error) {
		if strings.Contains(query, "Carmine") {
			return geocode.Location{Latitude: 40.73, Longitude: -74.0}, nil
		}
		return geocode.Location{}, geocode.ErrNoResult
	}}
	output, err := Run(context.Background(), Input{
		Payload: api.SharePayload{
			Url:  strPtr("https://www.instagram.com/p/PartialGeo/"),
			Text: &captionText,
		},
	}, Deps{Fetcher: &fakeFetcher{}, Geocoder: geocoder})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if output.Status != api.SubmissionStatusResolved {
		t.Errorf("status = %q, want resolved (one pin exists)", output.Status)
	}
	if len(output.Extractions) != 2 || len(output.Pins) != 1 {
		t.Errorf("extractions/pins = %d/%d, want 2/1", len(output.Extractions), len(output.Pins))
	}
	if stageStatus(output.Stages, api.Geocode) != api.StageStatusSucceeded {
		t.Errorf("geocode stage = %+v, want succeeded with partial count", output.Stages)
	}
	if stageStatus(output.Stages, api.CreatePin) != api.StageStatusSucceeded {
		t.Errorf("create_pin stage should succeed with one pin")
	}
}

func TestRunExtractionFailureStoresFailedState(t *testing.T) {
	fetcher := &fakeFetcher{caption: "Lunch at Joe's Pizza — no address here"}
	geocoder := &fakeGeocoder{location: geocode.Location{Latitude: 40.7, Longitude: -74}}

	output, err := Run(context.Background(), Input{
		Payload: api.SharePayload{Url: strPtr("https://www.instagram.com/p/NoAddr/")},
	}, Deps{Fetcher: fetcher, Geocoder: geocoder})
	if err != nil {
		t.Fatalf("Run() error = %v, want stored failed output", err)
	}
	if output.Status != api.SubmissionStatusFailed || output.Mode != api.SubmissionModeReal {
		t.Errorf("status/mode = %q/%q, want failed/real", output.Status, output.Mode)
	}
	if len(output.Extractions) != 0 || len(output.Pins) != 0 {
		t.Errorf("extractions/pins = %v/%v, want empty", output.Extractions, output.Pins)
	}
	if geocoder.called {
		t.Error("geocoder should not be called when no tier has a candidate")
	}
	assertStageNames(t, output.Stages, []api.StageName{
		api.Capture, api.FetchCaption, api.ClassifyEvidence, api.ExtractCandidate,
		api.FetchProfile, api.FetchWebsite, api.SearchNameCity,
		api.ResolveRestaurant, api.Geocode, api.CreatePin,
	})
	if stageStatus(output.Stages, api.ExtractCandidate) != api.StageStatusFailed {
		t.Errorf("extract_candidate not failed: %+v", output.Stages)
	}
	if stageStatus(output.Stages, api.ResolveRestaurant) != api.StageStatusFailed {
		t.Errorf("resolve_restaurant not failed: %+v", output.Stages)
	}
	if stageStatus(output.Stages, api.Geocode) != api.StageStatusSkipped || stageStatus(output.Stages, api.CreatePin) != api.StageStatusSkipped {
		t.Errorf("geocode/create_pin should be skipped: %+v", output.Stages)
	}
}

func TestRunCaptionGeocodeFailureKeepsExtractionButNoPin(t *testing.T) {
	fetcher := &fakeFetcher{caption: "Lunch at Joe's Pizza, 7 Carmine St, New York, NY 10014"}
	geocoder := &fakeGeocoder{err: geocode.ErrNoResult}

	output, err := Run(context.Background(), Input{
		Payload: api.SharePayload{Url: strPtr("https://www.instagram.com/p/GeoFail/")},
	}, Deps{Fetcher: fetcher, Geocoder: geocoder})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if output.Status != api.SubmissionStatusFailed {
		t.Errorf("status = %q, want failed", output.Status)
	}
	if len(output.Extractions) != 1 || output.Extractions[0].RestaurantName != "Joe's Pizza" {
		t.Errorf("extractions = %+v, want one Joe's Pizza", output.Extractions)
	}
	if len(output.Pins) != 0 {
		t.Errorf("pins = %+v, want none", output.Pins)
	}
	if output.Mode != api.SubmissionModeReal {
		t.Errorf("mode = %q, want real", output.Mode)
	}
	if stageStatus(output.Stages, api.Geocode) != api.StageStatusFailed {
		t.Errorf("geocode stage should be failed: %+v", output.Stages)
	}
	if stageStatus(output.Stages, api.CreatePin) != api.StageStatusSkipped {
		t.Errorf("create_pin should be skipped: %+v", output.Stages)
	}
}

func TestRunAggregatesCaptionAndProfileTiers(t *testing.T) {
	captionText := "Lunch at Joe's Pizza, 7 Carmine St, New York, NY 10014, then @spotb for dinner. #newyork"
	profileFetcher := &fakeProfileFetcher{profile: instagram.Profile{
		Handle:   "spotb",
		FullName: "Spot B",
		Bio:      "Spot B\n51 Grove St, New York, NY 10014",
	}}
	geocoder := &fakeGeocoder{handler: func(query string) (geocode.Location, error) {
		switch {
		case strings.Contains(query, "Carmine"):
			return geocode.Location{Latitude: 40.730556, Longitude: -74.00249, ConciseAddress: "7 Carmine Street, New York, New York 10014"}, nil
		case strings.Contains(query, "Grove"):
			return geocode.Location{Latitude: 40.73163, Longitude: -74.00474, ConciseAddress: "51 Grove Street, New York, New York 10014"}, nil
		}
		return geocode.Location{}, geocode.ErrNoResult
	}}

	output, err := Run(context.Background(), Input{
		Payload: api.SharePayload{
			Url:  strPtr("https://www.instagram.com/p/Aggregate/"),
			Text: &captionText,
		},
	}, Deps{Fetcher: &fakeFetcher{}, ProfileFetcher: profileFetcher, Geocoder: geocoder})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if output.Status != api.SubmissionStatusResolved {
		t.Fatalf("status = %q; stages=%+v", output.Status, output.Stages)
	}
	if len(output.Extractions) != 2 || len(output.Pins) != 2 {
		t.Fatalf("extractions/pins = %d/%d, want 2/2: %+v", len(output.Extractions), len(output.Pins), output.Extractions)
	}
	if output.Extractions[0].RestaurantName != "Joe's Pizza" || output.Extractions[0].EvidenceTypeUsed != api.EvidenceTypeCaption {
		t.Errorf("extraction[0] = %+v", output.Extractions[0])
	}
	if output.Extractions[1].RestaurantName != "Spot B" || output.Extractions[1].EvidenceTypeUsed != api.EvidenceTypeLinkedProfile {
		t.Errorf("extraction[1] = %+v", output.Extractions[1])
	}
	if stageStatus(output.Stages, api.FetchProfile) != api.StageStatusSucceeded {
		t.Errorf("fetch_profile not succeeded: %+v", output.Stages)
	}
	if stageStatus(output.Stages, api.SearchNameCity) != api.StageStatusSkipped {
		t.Errorf("search_name_city should be skipped once profile resolved: %+v", output.Stages)
	}
	if !containsEvidence(output.EvidenceProfile, api.EvidenceTypeLinkedProfile) {
		t.Errorf("evidence profile = %v", output.EvidenceProfile)
	}
}

func TestRunDedupeAcrossCaptionAndProfile(t *testing.T) {
	captionText := "Lunch at Joe's Pizza, 7 Carmine St, New York, NY 10014. Mention @joespizza #newyork"
	profileFetcher := &fakeProfileFetcher{profile: instagram.Profile{
		Handle:   "joespizza",
		FullName: "Joe's Pizza",
		Bio:      "Joe's Pizza\n7 Carmine Street, New York, New York 10014",
	}}
	geocoder := &fakeGeocoder{handler: func(query string) (geocode.Location, error) {
		return geocode.Location{Latitude: 40.730556, Longitude: -74.00249, ConciseAddress: "7 Carmine Street, New York, New York 10014"}, nil
	}}
	output, err := Run(context.Background(), Input{
		Payload: api.SharePayload{
			Url:  strPtr("https://www.instagram.com/p/Dedupe/"),
			Text: &captionText,
		},
	}, Deps{Fetcher: &fakeFetcher{}, ProfileFetcher: profileFetcher, Geocoder: geocoder})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(output.Extractions) != 1 || len(output.Pins) != 1 {
		t.Fatalf("extractions/pins = %d/%d, want deduped 1/1: %+v", len(output.Extractions), len(output.Pins), output.Extractions)
	}
	if output.Extractions[0].EvidenceTypeUsed != api.EvidenceTypeCaption {
		t.Errorf("priority evidence = %q, want caption kept", output.Extractions[0].EvidenceTypeUsed)
	}
	if output.Extractions[0].Address != "7 Carmine St, New York, NY 10014" {
		t.Errorf("address = %q, want caption address retained", output.Extractions[0].Address)
	}
	if !strings.Contains(output.Stages[4].Summary, "duplicate") {
		t.Errorf("profile stage summary = %q, want duplicate count", output.Stages[4].Summary)
	}
}

func TestRunMultipleProfileHandles(t *testing.T) {
	captionText := "Try @spota and @spotb #toronto"
	profileFetcher := &fakeProfileFetcher{profiles: map[string]instagram.Profile{
		"spota": {Handle: "spota", FullName: "Spot A", Bio: "Spot A\n10 King St, Toronto, ON M5H 2N2"},
		"spotb": {Handle: "spotb", FullName: "Spot B", Bio: "Spot B\n20 Queen St, Toronto, ON M5H 2N2"},
	}}
	geocoder := &fakeGeocoder{handler: func(query string) (geocode.Location, error) {
		switch {
		case strings.Contains(query, "10 King"):
			return geocode.Location{Latitude: 43.648, Longitude: -79.379, ConciseAddress: "10 King Street, Toronto, Ontario M5H 2N2"}, nil
		case strings.Contains(query, "20 Queen"):
			return geocode.Location{Latitude: 43.652, Longitude: -79.381, ConciseAddress: "20 Queen Street, Toronto, Ontario M5H 2N2"}, nil
		}
		return geocode.Location{}, geocode.ErrNoResult
	}}
	output, err := Run(context.Background(), Input{
		Payload: api.SharePayload{Url: strPtr("https://www.instagram.com/p/MultiProfiles/"), Text: &captionText},
	}, Deps{Fetcher: &fakeFetcher{}, ProfileFetcher: profileFetcher, Geocoder: geocoder})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(output.Extractions) != 2 || len(output.Pins) != 2 {
		t.Fatalf("extractions/pins = %d/%d, want 2/2: %+v", len(output.Extractions), len(output.Pins), output.Extractions)
	}
	if len(profileFetcher.handles) != 2 {
		t.Errorf("profile handles = %v, want both", profileFetcher.handles)
	}
}

func TestRunWebsiteMultipleStructuredAddresses(t *testing.T) {
	captionText := "See https://multi.example/locations"
	websiteFetcher := &fakeWebsiteFetcher{page: website.Page{
		URL:   "https://multi.example/locations",
		Title: "Multi Restaurant Group",
		Places: []website.StructuredPlace{
			{Name: "Spot A", Address: "10 King St, Toronto, ON M5H 2N2"},
			{Name: "Spot B", Address: "20 Queen St, Toronto, ON M5H 2N2"},
		},
	}}
	geocoder := &fakeGeocoder{handler: func(query string) (geocode.Location, error) {
		switch {
		case strings.Contains(query, "10 King"):
			return geocode.Location{Latitude: 43.648, Longitude: -79.379}, nil
		case strings.Contains(query, "20 Queen"):
			return geocode.Location{Latitude: 43.652, Longitude: -79.381}, nil
		}
		return geocode.Location{}, geocode.ErrNoResult
	}}
	output, err := Run(context.Background(), Input{
		Payload: api.SharePayload{Url: strPtr("https://www.instagram.com/p/MultiWebsite/"), Text: &captionText},
	}, Deps{Fetcher: &fakeFetcher{}, WebsiteFetcher: websiteFetcher, Geocoder: geocoder})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(output.Extractions) != 2 || len(output.Pins) != 2 {
		t.Fatalf("extractions/pins = %d/%d, want 2/2: %+v", len(output.Extractions), len(output.Pins), output.Extractions)
	}
	if stageStatus(output.Stages, api.FetchWebsite) != api.StageStatusSucceeded {
		t.Errorf("fetch_website not succeeded: %+v", output.Stages)
	}
}

func TestRunDhdcListedRestaurantsFairNameCitySearchAndValidation(t *testing.T) {
	captionText := "6 must-try restaurants in Toronto for 2027 Part 1 🇨🇦\n\n" +
		"1. Crosstown Craft Barbeque\n2. Gorditas Mexicanas, Plaza Latina\n3. Brasas Churrasqueira\n" +
		"4. Il Postino Ristorante\n5. Fuego’s\n6. The Sandwich King\n\n" +
		"Save this for 2027. Part 2 next 👀\n\n#toronto #torontofood #torontoeats #gtafood #bestfoodtoronto"
	geocoder := &fakeGeocoder{handler: func(query string) (geocode.Location, error) {
		lower := strings.ToLower(query)
		switch {
		case strings.Contains(lower, "fuego's toronto"):
			return geocode.Location{
				Latitude:       43.6777,
				Longitude:      -79.3395,
				DisplayName:    "Fuego's, Danforth Avenue, The Pocket, Toronto, Ontario, M4J 1L9, Canada",
				ConciseAddress: "Danforth Avenue, Toronto, Ontario M4J 1L9",
			}, nil
		case strings.Contains(lower, "plaza latina toronto"):
			return geocode.Location{
				Latitude:       43.7536,
				Longitude:      -79.5446,
				DisplayName:    "Plaza Latina, Milvan Drive, Toronto, Ontario, M9M 2A8, Canada",
				ConciseAddress: "Milvan Drive, Toronto, Ontario M9M 2A8",
			}, nil
		case strings.Contains(lower, "crosstown craft bbq toronto"):
			return geocode.Location{
				Latitude:       43.720346,
				Longitude:      -79.2895153,
				DisplayName:    "Crosstown Craft BBQ, 51 Comstock Road, Scarborough, Toronto, Ontario, M1L 2G6, Canada",
				ConciseAddress: "51 Comstock Road, Toronto, Ontario M1L 2G6",
			}, nil
		case strings.Contains(lower, "brasas churrasqueira ontario"):
			return geocode.Location{
				Latitude:       43.543212,
				Longitude:      -79.6920961,
				DisplayName:    "Brasas Churrasqueira, Glen Erin Drive, Mississauga, Ontario, L5L 3T6, Canada",
				ConciseAddress: "Glen Erin Drive, Mississauga, Ontario L5L 3T6",
			}, nil
		case strings.Contains(lower, "il postino ristorante ontario"):
			return geocode.Location{
				Latitude:       43.8675233,
				Longitude:      -79.31244,
				DisplayName:    "Il Postino Ristorante, 186, Main Street Unionville, Unionville, Markham, Ontario, L3R 2G9, Canada",
				ConciseAddress: "186 Main Street Unionville, Markham, Ontario L3R 2G9",
			}, nil
		case strings.Contains(lower, "the sandwich king toronto"):
			return geocode.Location{
				Latitude:       43.6487,
				Longitude:      -79.3960,
				DisplayName:    "The Sandwich Table, Richmond Street West, Toronto, Ontario, M5V 1X2, Canada",
				ConciseAddress: "Richmond Street West, Toronto, Ontario M5V 1X2",
			}, nil
		case strings.Contains(lower, "the sandwich king ontario"):
			return geocode.Location{
				Latitude:       43.2135,
				Longitude:      -79.8300,
				DisplayName:    "The King Sandwich, 310 King Street East, Hamilton, Ontario, L8N 1B9, Canada",
				ConciseAddress: "310 King Street East, Hamilton, Ontario L8N 1B9",
			}, nil
		}
		return geocode.Location{}, geocode.ErrNoResult
	}}

	output, err := Run(context.Background(), Input{
		Payload: api.SharePayload{Url: strPtr("https://www.instagram.com/p/Dhdc32ntHwc/"), Text: &captionText},
	}, Deps{Fetcher: &fakeFetcher{}, Geocoder: geocoder})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if output.Status != api.SubmissionStatusResolved || len(output.Extractions) != 5 || len(output.Pins) != 5 {
		t.Fatalf("status/extractions/pins = %q/%d/%d, want resolved/5/5: extractions=%+v stages=%+v", output.Status, len(output.Extractions), len(output.Pins), output.Extractions, output.Stages)
	}
	want := map[string]string{
		"Fuego’s":                  "Danforth Avenue, Toronto, Ontario M4J 1L9",
		"Plaza Latina":             "Milvan Drive, Toronto, Ontario M9M 2A8",
		"Crosstown Craft Barbeque": "51 Comstock Road, Toronto, Ontario M1L 2G6",
		"Brasas Churrasqueira":     "Glen Erin Drive, Mississauga, Ontario L5L 3T6",
		"Il Postino Ristorante":    "186 Main Street Unionville, Markham, Ontario L3R 2G9",
	}
	for _, extraction := range output.Extractions {
		address, ok := want[extraction.RestaurantName]
		if !ok {
			t.Errorf("unexpected extraction = %+v", extraction)
			continue
		}
		if extraction.Address != address || extraction.EvidenceTypeUsed != api.EvidenceTypeNameCitySearch {
			t.Errorf("extraction %q = %+v, want address %q evidence name_city_search", extraction.RestaurantName, extraction, address)
		}
		delete(want, extraction.RestaurantName)
	}
	if len(want) != 0 {
		t.Errorf("missing extractions: %+v", want)
	}

	for _, expected := range []string{
		"crosstown craft bbq toronto",
		"gorditas mexicanas",
		"brasa",
		"il postino ristorante ontario",
		"fuego's toronto",
		"the sandwich king toronto",
		"plaza latina toronto",
	} {
		found := false
		for _, query := range geocoder.queries {
			if strings.Contains(strings.ToLower(query), expected) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("geocoder queries missing %q: %v", expected, geocoder.queries)
		}
	}
	if len(geocoder.queries) > maxGeocodeAttemptsPerTier {
		t.Errorf("geocoder queries = %d, want <= %d", len(geocoder.queries), maxGeocodeAttemptsPerTier)
	}
	if len(geocoder.queries) > 10 {
		t.Errorf("Dhdc geocoder queries = %d, want <= 10 after query-plan trimming: %v", len(geocoder.queries), geocoder.queries)
	}
	for _, query := range geocoder.queries {
		lower := strings.ToLower(query)
		if strings.Contains(lower, "crosstown craft barbeque") {
			t.Errorf("query plan tried unmatched Barbeque spelling before BBQ alias: %q (all=%v)", query, geocoder.queries)
		}
		if strings.Contains(lower, "gorditas mexicanas plaza latina") {
			t.Errorf("query plan tried combined comma list entry before components: %q (all=%v)", query, geocoder.queries)
		}
	}

	var searchSummary string
	for _, stage := range output.Stages {
		if stage.Name == api.SearchNameCity {
			searchSummary = stage.Summary
		}
	}
	if !strings.Contains(searchSummary, "5 restaurant candidate(s)") {
		t.Errorf("search_name_city summary = %q, want resolved count 5", searchSummary)
	}
	if !strings.Contains(searchSummary, "The Sandwich King") {
		t.Errorf("search_name_city summary %q missing unresolved The Sandwich King", searchSummary)
	}
	for _, resolvedName := range []string{"Crosstown Craft Barbeque", "Brasas Churrasqueira", "Il Postino Ristorante", "Fuego’s", "Plaza Latina"} {
		if strings.Contains(searchSummary[strings.Index(searchSummary, "unresolved:"):], resolvedName) {
			t.Errorf("search_name_city summary lists resolved %q as unresolved: %q", resolvedName, searchSummary)
		}
	}
	if strings.Count(searchSummary, "The Sandwich King") != 1 {
		t.Errorf("search_name_city summary repeated unresolved candidate: %q", searchSummary)
	}
	if strings.Contains(searchSummary, "The Sandwich Table") || strings.Contains(searchSummary, "The King Sandwich") {
		t.Errorf("search_name_city summary includes rejected mismatch: %q", searchSummary)
	}
	for _, extraction := range output.Extractions {
		if strings.Contains(extraction.RestaurantName, "Sandwich") || strings.Contains(extraction.Address, "Richmond Street") || strings.Contains(extraction.Address, "King Street East") {
			t.Errorf("mismatched name/city result was stored: %+v", extraction)
		}
	}
}

func TestRunDhdcUsesPlacesFallbackForRemainingRestaurant(t *testing.T) {
	captionText := "6 must-try restaurants in Toronto for 2027 Part 1 🇨🇦\n\n" +
		"1. Crosstown Craft Barbeque\n2. Gorditas Mexicanas, Plaza Latina\n3. Brasas Churrasqueira\n" +
		"4. Il Postino Ristorante\n5. Fuego’s\n6. The Sandwich King\n\n" +
		"Save this for 2027. Part 2 next 👀\n\n#toronto #torontofood #torontoeats #gtafood #bestfoodtoronto"
	geocoder := &fakeGeocoder{handler: func(query string) (geocode.Location, error) {
		lower := strings.ToLower(query)
		switch {
		case strings.Contains(lower, "fuego's toronto"):
			return geocode.Location{Latitude: 43.6777, Longitude: -79.3395, DisplayName: "Fuego's, Danforth Avenue, Toronto, Ontario, M4J 1L9, Canada", ConciseAddress: "Danforth Avenue, Toronto, Ontario M4J 1L9"}, nil
		case strings.Contains(lower, "plaza latina toronto"):
			return geocode.Location{Latitude: 43.7536, Longitude: -79.5446, DisplayName: "Plaza Latina, Milvan Drive, Toronto, Ontario, M9M 2A8, Canada", ConciseAddress: "Milvan Drive, Toronto, Ontario M9M 2A8"}, nil
		case strings.Contains(lower, "crosstown craft bbq toronto"):
			return geocode.Location{Latitude: 43.720346, Longitude: -79.2895153, DisplayName: "Crosstown Craft BBQ, 51 Comstock Road, Scarborough, Ontario, M1L 2G6, Canada", ConciseAddress: "51 Comstock Road, Toronto, Ontario M1L 2G6"}, nil
		case strings.Contains(lower, "brasas churrasqueira ontario"):
			return geocode.Location{Latitude: 43.543212, Longitude: -79.6920961, DisplayName: "Brasas Churrasqueira, Glen Erin Drive, Mississauga, Ontario, L5L 3T6, Canada", ConciseAddress: "Glen Erin Drive, Mississauga, Ontario L5L 3T6"}, nil
		case strings.Contains(lower, "il postino ristorante ontario"):
			return geocode.Location{Latitude: 43.8675233, Longitude: -79.31244, DisplayName: "Il Postino Ristorante, 186, Main Street Unionville, Unionville, Markham, Ontario, L3R 2G9, Canada", ConciseAddress: "186 Main Street Unionville, Markham, Ontario L3R 2G9"}, nil
		case strings.Contains(lower, "the sandwich king toronto"):
			return geocode.Location{Latitude: 43.6487, Longitude: -79.3960, DisplayName: "The Sandwich Table, Richmond Street West, Toronto, Ontario, M5V 1X2, Canada"}, nil
		case strings.Contains(lower, "the sandwich king ontario"):
			return geocode.Location{Latitude: 43.2135, Longitude: -79.83, DisplayName: "The King Sandwich, 310 King Street East, Hamilton, Ontario, L8N 1B9, Canada"}, nil
		}
		return geocode.Location{}, geocode.ErrNoResult
	}}
	placesSearcher := &fakePlacesSearcher{handler: func(query string) ([]places.Place, error) {
		lower := strings.ToLower(query)
		switch {
		case strings.Contains(lower, "the sandwich king toronto"):
			return []places.Place{{
				Name:      "The Sandwich Table",
				Address:   "1 Richmond Street West, Toronto, ON, Canada",
				Latitude:  43.6487,
				Longitude: -79.396,
			}}, nil
		case strings.Contains(lower, "the sandwich king ontario"):
			return []places.Place{{
				Name:      "The Sandwich King",
				Address:   "1967 Taunton Rd, Clarington, ON L0B 1J0, Canada",
				Latitude:  43.9564486,
				Longitude: -78.7744397,
			}}, nil
		}
		return nil, nil
	}}

	output, err := Run(context.Background(), Input{
		Payload: api.SharePayload{Url: strPtr("https://www.instagram.com/p/Dhdc32ntHwc/"), Text: &captionText},
	}, Deps{Fetcher: &fakeFetcher{}, Geocoder: geocoder, Places: placesSearcher})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if output.Status != api.SubmissionStatusResolved || len(output.Extractions) != 6 || len(output.Pins) != 6 {
		t.Fatalf("status/extractions/pins = %q/%d/%d, want resolved/6/6: extractions=%+v stages=%+v", output.Status, len(output.Extractions), len(output.Pins), output.Extractions, output.Stages)
	}
	var sandwich *api.ExtractionResult
	for i := range output.Extractions {
		if output.Extractions[i].RestaurantName == "The Sandwich King" {
			sandwich = &output.Extractions[i]
		}
		if strings.Contains(output.Extractions[i].RestaurantName, "Table") {
			t.Errorf("mismatched Places result stored: %+v", output.Extractions[i])
		}
	}
	if sandwich == nil {
		t.Fatalf("missing The Sandwich King extraction: %+v", output.Extractions)
	}
	if sandwich.Address != "1967 Taunton Rd, Clarington, ON L0B 1J0, Canada" || sandwich.EvidenceTypeUsed != api.EvidenceTypeNameCitySearch {
		t.Errorf("sandwich extraction = %+v", *sandwich)
	}
	for _, query := range placesSearcher.calls {
		lower := strings.ToLower(query)
		if !strings.Contains(lower, "the sandwich king") {
			t.Errorf("Places provider called for already-resolved name: %q; all=%v", query, placesSearcher.calls)
		}
	}
	if len(placesSearcher.calls) == 0 || len(placesSearcher.calls) > maxPlacesQueriesPerTier {
		t.Errorf("Places calls = %v, want 1..%d", placesSearcher.calls, maxPlacesQueriesPerTier)
	}
	var searchSummary string
	for _, stage := range output.Stages {
		if stage.Name == api.SearchNameCity {
			searchSummary = stage.Summary
		}
	}
	if !strings.Contains(searchSummary, "6 restaurant candidate(s)") || !strings.Contains(searchSummary, "1 via Places fallback") {
		t.Errorf("search_name_city summary = %q, want 6 candidates with Places fallback", searchSummary)
	}
	if strings.Contains(searchSummary, "unresolved:") || strings.Contains(searchSummary, "not configured") {
		t.Errorf("search_name_city summary = %q, want no unresolved names", searchSummary)
	}
}

func TestRunMultipleNameCitySearches(t *testing.T) {
	captionText := "Try @spota and @spotb #toronto"
	profileFetcher := &fakeProfileFetcher{profiles: map[string]instagram.Profile{
		"spota": {Handle: "spota", FullName: "Spot A"},
		"spotb": {Handle: "spotb", FullName: "Spot B"},
	}}
	geocoder := &fakeGeocoder{handler: func(query string) (geocode.Location, error) {
		switch {
		case strings.Contains(query, "Spot A"):
			return geocode.Location{Latitude: 43.65, Longitude: -79.38, ConciseAddress: "10 King Street, Toronto, Ontario M5H 2N2"}, nil
		case strings.Contains(query, "Spot B"):
			return geocode.Location{Latitude: 43.66, Longitude: -79.39, ConciseAddress: "20 Queen Street, Toronto, Ontario M5H 2N2"}, nil
		}
		return geocode.Location{}, geocode.ErrNoResult
	}}
	output, err := Run(context.Background(), Input{
		Payload: api.SharePayload{Url: strPtr("https://www.instagram.com/p/MultiSearch/"), Text: &captionText},
	}, Deps{Fetcher: &fakeFetcher{}, ProfileFetcher: profileFetcher, Geocoder: geocoder})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(output.Extractions) != 2 || len(output.Pins) != 2 {
		t.Fatalf("extractions/pins = %d/%d, want 2/2", len(output.Extractions), len(output.Pins))
	}
	for _, extraction := range output.Extractions {
		if extraction.EvidenceTypeUsed != api.EvidenceTypeNameCitySearch {
			t.Errorf("evidence type = %q, want name_city_search", extraction.EvidenceTypeUsed)
		}
	}
	if stageStatus(output.Stages, api.SearchNameCity) != api.StageStatusSucceeded {
		t.Errorf("search_name_city not succeeded: %+v", output.Stages)
	}
	if !containsEvidence(output.EvidenceProfile, api.EvidenceTypeNameCitySearch) {
		t.Errorf("evidence profile = %v", output.EvidenceProfile)
	}
}

func TestRunTier1ProfileEmbedPartialAddressWithCityHint(t *testing.T) {
	fetcher := &fakeFetcher{err: errors.New("manual caption should skip fetch")}
	captionText := "One of the best steaks I've had in a while at @jssteakfrites and can't go wrong with unlimited fries. #torontofoodies #torontorestaurants"
	profileFetcher := &fakeProfileFetcher{profile: instagram.Profile{
		Handle:   "jssteakfrites",
		FullName: "J's Steak Frites",
		PostCaptions: []string{
			"We went to @jssteakfrites & they did not disappoint!\n\n📍577 College St.\n\nThe steaks were cooked to perfection.",
		},
	}}
	websiteFetcher := &fakeWebsiteFetcher{err: errors.New("should not be called")}
	geocoder := &fakeGeocoder{handler: func(query string) (geocode.Location, error) {
		lower := strings.ToLower(query)
		if strings.Contains(lower, "577 college st") && strings.Contains(lower, "toronto") {
			return geocode.Location{
				Latitude:       43.6552526,
				Longitude:      -79.4130886,
				DisplayName:    "J's, 577, College Street, Trinity-Bellwoods, Toronto, Ontario, M6G 1B2, Canada",
				ConciseAddress: "577 College Street, Toronto, Ontario M6G 1B2",
			}, nil
		}
		return geocode.Location{}, geocode.ErrNoResult
	}}

	output, err := Run(context.Background(), Input{
		Payload: api.SharePayload{
			Url:  strPtr("https://www.instagram.com/p/DhOpK6Yskz7/"),
			Text: &captionText,
		},
	}, Deps{Fetcher: fetcher, ProfileFetcher: profileFetcher, WebsiteFetcher: websiteFetcher, Geocoder: geocoder})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if output.Status != api.SubmissionStatusResolved || len(output.Extractions) != 1 || len(output.Pins) != 1 {
		t.Fatalf("unexpected output: status=%q extractions=%+v pins=%+v", output.Status, output.Extractions, output.Pins)
	}
	if !profileFetcher.called || len(profileFetcher.handles) != 1 || profileFetcher.handles[0] != "jssteakfrites" {
		t.Errorf("profile fetcher handles = %v", profileFetcher.handles)
	}
	if len(geocoder.queries) != 1 || !strings.Contains(strings.ToLower(geocoder.queries[0]), "577 college st") || !strings.Contains(strings.ToLower(geocoder.queries[0]), "toronto") {
		t.Errorf("geocoder queries = %v, want address + toronto hint", geocoder.queries)
	}
	extraction := output.Extractions[0]
	if extraction.RestaurantName != "J's Steak Frites" || extraction.Address != "577 College Street, Toronto, Ontario M6G 1B2" || extraction.EvidenceTypeUsed != api.EvidenceTypeLinkedProfile {
		t.Errorf("extraction = %+v", extraction)
	}
	if output.Pins[0].Address != "577 College Street, Toronto, Ontario M6G 1B2" || output.Pins[0].Latitude != 43.6552526 {
		t.Errorf("pin = %+v", output.Pins[0])
	}
	if stageStatus(output.Stages, api.FetchProfile) != api.StageStatusSucceeded {
		t.Errorf("fetch_profile not succeeded: %+v", output.Stages)
	}
	if stageStatus(output.Stages, api.SearchNameCity) != api.StageStatusSkipped {
		t.Errorf("search_name_city should be skipped after profile resolution: %+v", output.Stages)
	}
	if !reflect.DeepEqual(output.EvidenceProfile, []api.EvidenceType{api.EvidenceTypeCaption, api.EvidenceTypeLinkedProfile}) {
		t.Errorf("evidence profile = %v", output.EvidenceProfile)
	}
}

func TestRunWebsiteResolution(t *testing.T) {
	captionText := "Check out @someplace! Menu: https://restaurant.example/menu"
	profileFetcher := &fakeProfileFetcher{profile: instagram.Profile{Handle: "someplace", FullName: "Some Place"}}
	websiteFetcher := &fakeWebsiteFetcher{page: website.Page{
		URL:   "https://restaurant.example/menu",
		Title: "Some Place | Toronto",
		Text:  "Visit Some Place at 123 Queen St W, Toronto, ON M5H 2N2",
	}}
	geocoder := &fakeGeocoder{location: geocode.Location{Latitude: 43.65, Longitude: -79.38, DisplayName: "123 Queen St W, Toronto, ON"}}

	output, err := Run(context.Background(), Input{
		Payload: api.SharePayload{
			Url:  strPtr("https://www.instagram.com/p/Website1/"),
			Text: &captionText,
		},
	}, Deps{Fetcher: &fakeFetcher{}, ProfileFetcher: profileFetcher, WebsiteFetcher: websiteFetcher, Geocoder: geocoder})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if output.Status != api.SubmissionStatusResolved || len(output.Extractions) != 1 || len(output.Pins) != 1 {
		t.Fatalf("unexpected output: status=%q extractions=%+v pins=%+v", output.Status, output.Extractions, output.Pins)
	}
	if !websiteFetcher.called || len(websiteFetcher.urls) != 1 || websiteFetcher.urls[0] != "https://restaurant.example/menu" {
		t.Errorf("website fetch urls = %v", websiteFetcher.urls)
	}
	if stageStatus(output.Stages, api.FetchProfile) != api.StageStatusFailed {
		t.Errorf("fetch_profile should be failed (no address): %+v", output.Stages)
	}
	if stageStatus(output.Stages, api.FetchWebsite) != api.StageStatusSucceeded {
		t.Errorf("fetch_website not succeeded: %+v", output.Stages)
	}
	if stageStatus(output.Stages, api.SearchNameCity) != api.StageStatusSkipped {
		t.Errorf("search_name_city should be skipped: %+v", output.Stages)
	}
	extraction := output.Extractions[0]
	if extraction.RestaurantName != "Some Place" || extraction.Address != "123 Queen St W, Toronto, ON M5H 2N2" || extraction.EvidenceTypeUsed != api.EvidenceTypeWebsite {
		t.Errorf("extraction = %+v", extraction)
	}
	if !containsEvidence(output.EvidenceProfile, api.EvidenceTypeWebsite) {
		t.Errorf("evidence profile = %v, want website", output.EvidenceProfile)
	}
}

func TestRunTier3NameCitySearchAcceptsTopResult(t *testing.T) {
	captionText := "Dinner at @someplace #toronto"
	profileFetcher := &fakeProfileFetcher{profile: instagram.Profile{Handle: "someplace", FullName: "Some Place"}}
	geocoder := &fakeGeocoder{handler: func(query string) (geocode.Location, error) {
		if strings.Contains(strings.ToLower(query), "some place") && strings.Contains(strings.ToLower(query), "toronto") {
			return geocode.Location{Latitude: 43.65, Longitude: -79.38, DisplayName: "Some Place, 99 King St W, Toronto, ON", ConciseAddress: "99 King St W, Toronto, Ontario M5H 2N2"}, nil
		}
		return geocode.Location{}, geocode.ErrNoResult
	}}

	output, err := Run(context.Background(), Input{
		Payload: api.SharePayload{
			Url:  strPtr("https://www.instagram.com/p/NameCity1/"),
			Text: &captionText,
		},
	}, Deps{Fetcher: &fakeFetcher{}, ProfileFetcher: profileFetcher, Geocoder: geocoder})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if output.Status != api.SubmissionStatusResolved || len(output.Extractions) != 1 {
		t.Fatalf("unexpected output: status=%q extractions=%+v", output.Status, output.Extractions)
	}
	if len(geocoder.queries) == 0 || !strings.Contains(strings.ToLower(geocoder.queries[0]), "some place") || !strings.Contains(strings.ToLower(geocoder.queries[0]), "toronto") {
		t.Errorf("geocoder queries = %v, want name + city hint", geocoder.queries)
	}
	if stageStatus(output.Stages, api.FetchProfile) != api.StageStatusFailed {
		t.Errorf("fetch_profile should be failed: %+v", output.Stages)
	}
	if stageStatus(output.Stages, api.FetchWebsite) != api.StageStatusSkipped {
		t.Errorf("fetch_website should be skipped (no links): %+v", output.Stages)
	}
	if stageStatus(output.Stages, api.SearchNameCity) != api.StageStatusSucceeded {
		t.Errorf("search_name_city not succeeded: %+v", output.Stages)
	}
	extraction := output.Extractions[0]
	if extraction.RestaurantName != "Some Place" || extraction.Address != "99 King St W, Toronto, Ontario M5H 2N2" || extraction.EvidenceTypeUsed != api.EvidenceTypeNameCitySearch {
		t.Errorf("extraction = %+v", extraction)
	}
	if !containsEvidence(output.EvidenceProfile, api.EvidenceTypeNameCitySearch) {
		t.Errorf("evidence profile = %v, want name_city_search", output.EvidenceProfile)
	}
}

func TestRunAllTiersFailStoresFailedState(t *testing.T) {
	captionText := "Dinner at @unknownplace #toronto"
	profileFetcher := &fakeProfileFetcher{profile: instagram.Profile{Handle: "unknownplace", FullName: "Unknown Place"}}
	geocoder := &fakeGeocoder{err: geocode.ErrNoResult}

	output, err := Run(context.Background(), Input{
		Payload: api.SharePayload{
			Url:  strPtr("https://www.instagram.com/p/AllFail/"),
			Text: &captionText,
		},
	}, Deps{Fetcher: &fakeFetcher{}, ProfileFetcher: profileFetcher, Geocoder: geocoder})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if output.Status != api.SubmissionStatusFailed || output.Mode != api.SubmissionModeReal {
		t.Errorf("status/mode = %q/%q, want failed/real", output.Status, output.Mode)
	}
	if len(output.Extractions) != 0 || len(output.Pins) != 0 {
		t.Errorf("extractions/pins = %v/%v, want empty", output.Extractions, output.Pins)
	}
	if stageStatus(output.Stages, api.FetchProfile) != api.StageStatusFailed {
		t.Errorf("fetch_profile not failed: %+v", output.Stages)
	}
	if stageStatus(output.Stages, api.FetchWebsite) != api.StageStatusSkipped {
		t.Errorf("fetch_website not skipped: %+v", output.Stages)
	}
	if stageStatus(output.Stages, api.SearchNameCity) != api.StageStatusFailed {
		t.Errorf("search_name_city not failed: %+v", output.Stages)
	}
	if stageStatus(output.Stages, api.ResolveRestaurant) != api.StageStatusFailed {
		t.Errorf("resolve_restaurant not failed: %+v", output.Stages)
	}
	if len(geocoder.queries) > maxGeocodeAttemptsPerTier {
		t.Errorf("geocoder queries = %d, want <= %d", len(geocoder.queries), maxGeocodeAttemptsPerTier)
	}
}

func TestRunDf3MultiRestaurantRegression(t *testing.T) {
	captionText := "If you only had one day in Ottawa, here’s where @insta.noodls would take you to eat ⬇️\n\n" +
		"1) Di Rienzo’s Grocery for their sandwiches (try the Alexi’s Diavolo) \n\n" +
		"2) @shawarma.almouna beef and chicken mixed shawarma plate\n\n" +
		"3) @loufastfood for their spicy buffalo chicken & spicy sausages specialty poutine\n\n" +
		"4) @nagisushiorleans sushi & sashimi combination, kaisen chirashi\n\n" +
		"5) @mooshuicecream kabocha pumpkin spice cheesecake ice cream sandwich, vietnamese coffee brownie ice cream sandwich\n\n" +
		"#MyOttawa #ottawa #ottawaeats #foodies #eating"
	profileFetcher := &fakeProfileFetcher{profiles: map[string]instagram.Profile{
		"insta.noodls": {Handle: "insta.noodls", FullName: "Clement Leung"},
		"shawarma.almouna": {
			Handle:   "shawarma.almouna",
			FullName: "Posts",
			Bio:      "Mediterranean food\n1266 Wellington street west Ottawa\nK1Y 3A5",
			PostCaptions: []string{
				"Raffle sponsors include @shawarma.almouna; see you at the Bike Café (79 Sparks st)",
			},
		},
		"loufastfood": {
			Handle:   "loufastfood",
			FullName: "Lou Fast Food",
			Bio:      "Family owned since 1987\n📍 Kent & Slater - Mon-Fri from 11-2pm\n📍 Queen & Metcalfe - Mon-Fri from 11-2pm",
			PostCaptions: []string{
				"Day 2 - Orleans Poutine Festival\n255 Centrum Blvd\nSaturday 12-9pm",
			},
		},
		"nagisushiorleans": {Handle: "nagisushiorleans", FullName: "Nagi Sushi 🍣", Bio: "Sushi & sashimi"},
		"mooshuicecream": {
			Handle:   "mooshuicecream",
			FullName: "Moo Shu Ice Cream & Kitchen",
			Bio:      "Ice cream shop\n1130 Wellington St W Ottawa\nK1Y 2Y2",
		},
	}}
	geocoder := &fakeGeocoder{handler: func(query string) (geocode.Location, error) {
		lower := strings.ToLower(query)
		switch {
		case strings.Contains(lower, "1266 wellington street west") && strings.Contains(lower, "ottawa"):
			return geocode.Location{
				Latitude:       45.4019,
				Longitude:      -75.7329,
				DisplayName:    "Shawarma AL Mouna, 1266, Wellington Street West, Ottawa, Ontario, K1Y 3A5, Canada",
				ConciseAddress: "1266 Wellington Street West, Ottawa, Ontario K1Y 3A5",
			}, nil
		case strings.Contains(lower, "kent / slater") && strings.Contains(lower, "ottawa"):
			return geocode.Location{
				Latitude:       45.417977,
				Longitude:      -75.702665,
				DisplayName:    "Slater / Kent, Slater Street, Ottawa, Ontario, K1R 7Z0, Canada",
				ConciseAddress: "Slater Street, Ottawa, Ontario K1R 7Z0",
			}, nil
		case strings.Contains(lower, "1130 wellington st w") && strings.Contains(lower, "ottawa"):
			return geocode.Location{
				Latitude:       45.4018221,
				Longitude:      -75.726586,
				DisplayName:    "Tim Hortons, 1130, Wellington Street West, Ottawa, Ontario, K1Y 2Y2, Canada",
				ConciseAddress: "1130 Wellington Street West, Ottawa, Ontario K1Y 2Y2",
			}, nil
		case strings.Contains(lower, "di rienzo grocery") && strings.Contains(lower, "ottawa"):
			return geocode.Location{
				Latitude:       45.3979,
				Longitude:      -75.7145,
				DisplayName:    "Di Rienzo Grocery & Deli, 111, Beech Street, Ottawa, Ontario, K1S 4P1, Canada",
				ConciseAddress: "111 Beech Street, Ottawa, Ontario K1S 4P1",
			}, nil
		case strings.Contains(lower, "nagi sushi") && strings.Contains(lower, "ottawa"):
			return geocode.Location{
				Latitude:       45.4671691,
				Longitude:      -75.532491,
				DisplayName:    "Nagi Sushi, 2208, St. Joseph Boulevard, Ottawa, Ontario, K1C 1C3, Canada",
				ConciseAddress: "2208 St. Joseph Boulevard, Ottawa, Ontario K1C 1C3",
			}, nil
		}
		return geocode.Location{}, geocode.ErrNoResult
	}}

	output, err := Run(context.Background(), Input{
		Payload: api.SharePayload{Url: strPtr("https://www.instagram.com/p/Df3UfaED6Ny/"), Text: &captionText},
	}, Deps{Fetcher: &fakeFetcher{}, ProfileFetcher: profileFetcher, Geocoder: geocoder})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if output.Status != api.SubmissionStatusResolved {
		t.Fatalf("status = %q, want resolved; stages=%+v", output.Status, output.Stages)
	}
	if len(output.Extractions) != 5 || len(output.Pins) != 5 {
		t.Fatalf("extractions/pins = %d/%d, want 5/5: extractions=%+v pins=%+v", len(output.Extractions), len(output.Pins), output.Extractions, output.Pins)
	}

	want := map[string]struct {
		address  string
		evidence api.EvidenceType
	}{
		"Di Rienzo’s Grocery":         {address: "111 Beech Street, Ottawa, Ontario K1S 4P1", evidence: api.EvidenceTypeNameCitySearch},
		"Shawarma AL Mouna":           {address: "1266 Wellington Street West, Ottawa, Ontario K1Y 3A5", evidence: api.EvidenceTypeLinkedProfile},
		"Lou Fast Food":               {address: "Kent & Slater, Ottawa", evidence: api.EvidenceTypeLinkedProfile},
		"Nagi Sushi 🍣":                {address: "2208 St. Joseph Boulevard, Ottawa, Ontario K1C 1C3", evidence: api.EvidenceTypeNameCitySearch},
		"Moo Shu Ice Cream & Kitchen": {address: "1130 Wellington Street West, Ottawa, Ontario K1Y 2Y2", evidence: api.EvidenceTypeLinkedProfile},
	}
	for _, extraction := range output.Extractions {
		expectation, ok := want[extraction.RestaurantName]
		if !ok {
			t.Errorf("unexpected extraction = %+v", extraction)
			continue
		}
		if extraction.Address != expectation.address || extraction.EvidenceTypeUsed != expectation.evidence {
			t.Errorf("extraction %q = %+v, want address %q evidence %q", extraction.RestaurantName, extraction, expectation.address, expectation.evidence)
		}
		delete(want, extraction.RestaurantName)
	}
	if len(want) != 0 {
		t.Errorf("missing extractions: %+v", want)
	}

	if len(profileFetcher.handles) != 4 {
		t.Errorf("profile handles = %v, want 4 restaurant handles (no creator)", profileFetcher.handles)
	}
	for _, handle := range profileFetcher.handles {
		if handle == "insta.noodls" {
			t.Errorf("creator handle insta.noodls should not be fetched: %v", profileFetcher.handles)
		}
	}

	for _, query := range geocoder.queries {
		lower := strings.ToLower(query)
		for _, forbidden := range []string{"myottawa", "foodies", "79 sparks", "255 centrum", "clement leung"} {
			if strings.Contains(lower, forbidden) {
				t.Errorf("geocoder query %q contains forbidden %q; all queries=%v", query, forbidden, geocoder.queries)
			}
		}
	}
	for _, extraction := range output.Extractions {
		if extraction.RestaurantName == "Posts" || extraction.RestaurantName == "Clement Leung" {
			t.Errorf("invalid extraction name stored: %+v", extraction)
		}
		if strings.Contains(extraction.Address, "79 Sparks") || strings.Contains(extraction.Address, "255 Centrum") {
			t.Errorf("unrelated profile post address stored: %+v", extraction)
		}
	}

	var classifySummary string
	for _, stage := range output.Stages {
		if stage.Name == api.ClassifyEvidence {
			classifySummary = stage.Summary
		}
	}
	if !strings.Contains(classifySummary, "5 restaurant candidate(s)") {
		t.Errorf("classify_evidence summary = %q, want count 5", classifySummary)
	}
	for _, label := range []string{"Di Rienzo’s Grocery", "@shawarma.almouna", "@loufastfood", "@nagisushiorleans", "@mooshuicecream"} {
		if !strings.Contains(classifySummary, label) {
			t.Errorf("classify_evidence summary %q missing %q", classifySummary, label)
		}
	}
	if strings.Contains(classifySummary, "insta.noodls") {
		t.Errorf("classify_evidence summary should exclude intro creator mention: %q", classifySummary)
	}
}

func TestRunInfersBrandHashtagProfileWhenCaptionHasNoHandle(t *testing.T) {
	captionText := "We are at the famous Lambos Deli located in dundas west Toronto trying out the itslian trio. " +
		"There was a lot of hype about this toronto food spot so I came out to crush a sandwhich and see if it was worth it. " +
		"#torontofood #lambosdeli #torontoeats #torontofoodie"
	profileFetcher := &fakeProfileFetcher{profiles: map[string]instagram.Profile{
		"lambosdeli": {
			Handle:   "lambosdeli",
			FullName: "Lambo’s Deli",
			MetaDescription: "30K Followers, 494 Following, 259 Posts - Lambo’s Deli (@lambosdeli) on Instagram: \"From our deli to your belly\n" +
				"📍 Dundas West: 176 Bellwoods Ave.\n📍 Leslieville: 1372 Queen St. E.\"",
		},
		"billyloveofficial": {
			Handle:   "billyloveofficial",
			FullName: "William Lovatsis",
			Bio:      "999 Wrong St, Toronto, ON M5V 1A1",
		},
		"torontofood": {Handle: "torontofood", FullName: "Toronto Food", Bio: "123 Fake St, Toronto, ON M5V 1A1"},
	}}
	geocoder := &fakeGeocoder{handler: func(query string) (geocode.Location, error) {
		lower := strings.ToLower(query)
		switch {
		case strings.Contains(lower, "176 bellwoods"):
			return geocode.Location{
				Latitude:       43.6471,
				Longitude:      -79.4146,
				DisplayName:    "Lambo’s Deli & Grocery, 176, Bellwoods Avenue, Toronto, Ontario, M6J 2K6, Canada",
				ConciseAddress: "176 Bellwoods Avenue, Toronto, Ontario M6J 2K6",
			}, nil
		case strings.Contains(lower, "1372 queen"):
			return geocode.Location{
				Latitude:       43.6636,
				Longitude:      -79.3335,
				DisplayName:    "Lambo's Deli, 1372, Queen Street East, Toronto, Ontario, M4L 1E2, Canada",
				ConciseAddress: "1372 Queen Street East, Toronto, Ontario M4L 1E2",
			}, nil
		}
		return geocode.Location{}, geocode.ErrNoResult
	}}

	output, err := Run(context.Background(), Input{
		Payload: api.SharePayload{Url: strPtr("https://www.instagram.com/p/CvAonmztJ8-/")},
	}, Deps{Fetcher: &fakeFetcher{caption: captionText, author: "billyloveofficial"}, ProfileFetcher: profileFetcher, Geocoder: geocoder})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(profileFetcher.handles) != 1 || profileFetcher.handles[0] != "lambosdeli" {
		t.Errorf("profile handles = %v, want [lambosdeli] only (creator author must not be inferred)", profileFetcher.handles)
	}
	if output.Status != api.SubmissionStatusResolved || len(output.Extractions) != 2 || len(output.Pins) != 2 {
		t.Fatalf("status/extractions/pins = %q/%d/%d, want resolved/2/2: %+v stages=%+v", output.Status, len(output.Extractions), len(output.Pins), output.Extractions, output.Stages)
	}
	wantAddresses := map[string]bool{
		"176 Bellwoods Avenue, Toronto, Ontario M6J 2K6":   false,
		"1372 Queen Street East, Toronto, Ontario M4L 1E2": false,
	}
	for _, extraction := range output.Extractions {
		if extraction.RestaurantName != "Lambo’s Deli" {
			t.Errorf("restaurant name = %q, want shared Lambo’s Deli", extraction.RestaurantName)
		}
		if extraction.EvidenceTypeUsed != api.EvidenceTypeLinkedProfile {
			t.Errorf("evidence = %q, want linked_profile", extraction.EvidenceTypeUsed)
		}
		seen, ok := wantAddresses[extraction.Address]
		if !ok {
			t.Errorf("unexpected branch address = %q", extraction.Address)
			continue
		}
		if seen {
			t.Errorf("duplicate branch address = %q", extraction.Address)
		}
		wantAddresses[extraction.Address] = true
	}
	for address, seen := range wantAddresses {
		if !seen {
			t.Errorf("missing branch address %q", address)
		}
	}
	var classifySummary string
	for _, stage := range output.Stages {
		if stage.Name == api.ClassifyEvidence {
			classifySummary = stage.Summary
		}
	}
	if !strings.Contains(classifySummary, "1 restaurant candidate(s): @lambosdeli") {
		t.Errorf("classify_evidence summary = %q, want inferred @lambosdeli candidate", classifySummary)
	}
}

func TestRunDirectProfileURLResolvesMultipleLocations(t *testing.T) {
	profileFetcher := &fakeProfileFetcher{profile: instagram.Profile{
		Handle:   "lambosdeli",
		FullName: "Lambo’s Deli",
		MetaDescription: "30K Followers, 494 Following, 259 Posts - Lambo’s Deli (@lambosdeli) on Instagram: \"From our deli to your belly\n" +
			"📍 Dundas West: 176 Bellwoods Ave.\n📍 Leslieville: 1372 Queen St. E.\"",
	}}
	geocoder := &fakeGeocoder{handler: func(query string) (geocode.Location, error) {
		lower := strings.ToLower(query)
		switch {
		case strings.Contains(lower, "176 bellwoods"):
			return geocode.Location{
				Latitude:       43.6471,
				Longitude:      -79.4146,
				DisplayName:    "Lambo’s Deli & Grocery, 176, Bellwoods Avenue, Toronto, Ontario, M6J 2K6, Canada",
				ConciseAddress: "176 Bellwoods Avenue, Toronto, Ontario M6J 2K6",
			}, nil
		case strings.Contains(lower, "1372 queen"):
			return geocode.Location{
				Latitude:       43.6636,
				Longitude:      -79.3335,
				DisplayName:    "Lambo's Deli, 1372, Queen Street East, Toronto, Ontario, M4L 1E2, Canada",
				ConciseAddress: "1372 Queen Street East, Toronto, Ontario M4L 1E2",
			}, nil
		}
		return geocode.Location{}, geocode.ErrNoResult
	}}

	output, err := Run(context.Background(), Input{
		Payload: api.SharePayload{Url: strPtr("https://www.instagram.com/lambosdeli/")},
	}, Deps{Fetcher: &fakeFetcher{err: errors.New("should not fetch caption")}, ProfileFetcher: profileFetcher, Geocoder: geocoder})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if output.Status != api.SubmissionStatusResolved || len(output.Extractions) != 2 || len(output.Pins) != 2 {
		t.Fatalf("status/extractions/pins = %q/%d/%d, want resolved/2/2: extractions=%+v stages=%+v", output.Status, len(output.Extractions), len(output.Pins), output.Extractions, output.Stages)
	}
	for _, query := range geocoder.queries {
		lower := strings.ToLower(query)
		for _, junk := range []string{"followers", "following", "lambo’s", "deli"} {
			if strings.Contains(lower, junk) {
				t.Errorf("geocoder query %q contains MetaDescription noise %q; all=%v", query, junk, geocoder.queries)
			}
		}
	}
}

func TestRunWebsiteFollowsLocationPagesForMultipleBranches(t *testing.T) {
	captionText := "Check out @spot #toronto"
	profileFetcher := &fakeProfileFetcher{profile: instagram.Profile{
		Handle:          "spot",
		FullName:        "Spot",
		WebsiteLinks:    []string{"https://spot.example/"},
		PostCaptions:    nil,
		MetaDescription: "Spot",
	}}
	pages := map[string]website.Page{
		"https://spot.example/": {
			URL:   "https://spot.example/",
			Title: "Spot",
			Text:  "Visit Spot in Toronto.",
			Links: []string{
				"https://spot.example/locations",
				"https://spot.example/about",
				"https://other.example/locations",
			},
		},
		"https://spot.example/locations": {
			URL:   "https://spot.example/locations",
			Title: "Spot Locations",
			Text:  "Downtown: 10 King St, Toronto, ON M5H 2N2\nUptown: 20 Queen St, Toronto, ON M5H 2N2",
		},
	}
	websiteFetcher := &fakeWebsiteFetcher{pages: pages}
	geocoder := &fakeGeocoder{handler: func(query string) (geocode.Location, error) {
		lower := strings.ToLower(query)
		switch {
		case strings.Contains(lower, "10 king"):
			return geocode.Location{Latitude: 43.648, Longitude: -79.379, DisplayName: "Spot, 10, King Street, Toronto, Ontario, M5H 2N2, Canada", ConciseAddress: "10 King Street, Toronto, Ontario M5H 2N2"}, nil
		case strings.Contains(lower, "20 queen"):
			return geocode.Location{Latitude: 43.652, Longitude: -79.381, DisplayName: "Spot, 20, Queen Street, Toronto, Ontario, M5H 2N2, Canada", ConciseAddress: "20 Queen Street, Toronto, Ontario M5H 2N2"}, nil
		}
		return geocode.Location{}, geocode.ErrNoResult
	}}

	output, err := Run(context.Background(), Input{
		Payload: api.SharePayload{Url: strPtr("https://www.instagram.com/p/LocationsPage/"), Text: &captionText},
	}, Deps{Fetcher: &fakeFetcher{}, ProfileFetcher: profileFetcher, WebsiteFetcher: websiteFetcher, Geocoder: geocoder})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if stageStatus(output.Stages, api.FetchWebsite) != api.StageStatusSucceeded {
		t.Fatalf("fetch_website should succeed: %+v", output.Stages)
	}
	if len(output.Extractions) != 2 || len(output.Pins) != 2 {
		t.Fatalf("extractions/pins = %d/%d, want 2/2: %+v", len(output.Extractions), len(output.Pins), output.Extractions)
	}
	for _, extraction := range output.Extractions {
		if extraction.RestaurantName != "Spot" || extraction.EvidenceTypeUsed != api.EvidenceTypeWebsite {
			t.Errorf("extraction = %+v, want shared Spot website branch", extraction)
		}
	}
	seenURLs := map[string]bool{}
	for _, fetched := range websiteFetcher.urls {
		seenURLs[fetched] = true
	}
	if !seenURLs["https://spot.example/"] || !seenURLs["https://spot.example/locations"] {
		t.Errorf("website fetch urls = %v, want homepage + same-site locations page", websiteFetcher.urls)
	}
	for _, fetched := range websiteFetcher.urls {
		if strings.Contains(fetched, "other.example") || strings.HasSuffix(fetched, "/about") {
			t.Errorf("website fetch followed unrelated link %q; all=%v", fetched, websiteFetcher.urls)
		}
	}
}

func TestRunDgSkAuthorProfileAndPartialCaptionAddress(t *testing.T) {
	captionText := "Three of our chef's Cory’s favourite pastas: squash pasta in brown butter, a rich lasagna with a crispy top, and lobster scarpinocc topped with caviar.\n\n" +
		"📍 9 Church Street, Toronto\nReservations via the link in bio.\n\n" +
		"#NotteRistorante #TorontoEats #ItalianRestaurantToronto"
	profileFetcher := &fakeProfileFetcher{profile: instagram.Profile{
		Handle:   "notte.ristorante",
		FullName: "Notte Ristorante",
	}}
	geocoder := &fakeGeocoder{handler: func(query string) (geocode.Location, error) {
		lower := strings.ToLower(query)
		if strings.Contains(lower, "9 church") && strings.Contains(lower, "toronto") {
			return geocode.Location{
				Latitude:       43.6508,
				Longitude:      -79.3755,
				DisplayName:    "Amano Trattoria, 9, Church Street, Toronto, Ontario, M5E 1M2, Canada",
				ConciseAddress: "9 Church Street, Toronto, Ontario M5E 1M2",
			}, nil
		}
		return geocode.Location{}, geocode.ErrNoResult
	}}

	output, err := Run(context.Background(), Input{
		Payload: api.SharePayload{Url: strPtr("https://www.instagram.com/p/DgSkZO7svba/")},
	}, Deps{
		Fetcher:        &fakeFetcher{caption: captionText, author: "notte.ristorante"},
		ProfileFetcher: profileFetcher,
		Geocoder:       geocoder,
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(profileFetcher.handles) != 1 || profileFetcher.handles[0] != "notte.ristorante" {
		t.Errorf("profile handles = %v, want [notte.ristorante]", profileFetcher.handles)
	}
	if output.Status != api.SubmissionStatusResolved || len(output.Extractions) != 1 || len(output.Pins) != 1 {
		t.Fatalf("status/extractions/pins = %q/%d/%d, want resolved/1/1: extractions=%+v stages=%+v", output.Status, len(output.Extractions), len(output.Pins), output.Extractions, output.Stages)
	}
	extraction := output.Extractions[0]
	if extraction.RestaurantName != "Notte Ristorante" ||
		extraction.Address != "9 Church Street, Toronto, Ontario M5E 1M2" ||
		extraction.EvidenceTypeUsed != api.EvidenceTypeLinkedProfile {
		t.Errorf("extraction = %+v, want Notte Ristorante at 9 Church Street with linked_profile", extraction)
	}
	if strings.Contains(extraction.RestaurantName, "Amano") {
		t.Errorf("geocoder amenity name leaked into extraction: %+v", extraction)
	}
	var classifySummary, extractSummary string
	for _, stage := range output.Stages {
		switch stage.Name {
		case api.ClassifyEvidence:
			classifySummary = stage.Summary
		case api.ExtractCandidate:
			extractSummary = stage.Summary
		}
	}
	if !strings.Contains(classifySummary, "1 restaurant candidate(s): @notte.ristorante") || !strings.Contains(classifySummary, "linked_profile") {
		t.Errorf("classify_evidence summary = %q, want author candidate @notte.ristorante with linked_profile", classifySummary)
	}
	if !strings.Contains(strings.ToLower(extractSummary), "partial") {
		t.Errorf("extract_candidate summary = %q, want partial address clue note", extractSummary)
	}
	if stageStatus(output.Stages, api.FetchProfile) != api.StageStatusSucceeded {
		t.Errorf("fetch_profile should succeed: %+v", output.Stages)
	}
	if stageStatus(output.Stages, api.SearchNameCity) != api.StageStatusSkipped {
		t.Errorf("search_name_city should be skipped: %+v", output.Stages)
	}
}

func TestRunRejectsInferredProfileWhenCaptionIdentityDoesNotMatch(t *testing.T) {
	captionText := "We are at the famous Lambos Deli in Toronto #lambosdeli #torontofood"
	profileFetcher := &fakeProfileFetcher{profiles: map[string]instagram.Profile{
		"lambosdeli": {Handle: "lambosdeli", FullName: "Unrelated Bakery", Bio: "176 Bellwoods Ave.\nToronto, ON"},
	}}
	geocoder := &fakeGeocoder{handler: func(query string) (geocode.Location, error) {
		return geocode.Location{Latitude: 43.6471, Longitude: -79.4146, ConciseAddress: "176 Bellwoods Avenue, Toronto, Ontario M6J 2K6"}, nil
	}}

	output, err := Run(context.Background(), Input{
		Payload: api.SharePayload{Url: strPtr("https://www.instagram.com/p/CvAonmztJ8-/"), Text: &captionText},
	}, Deps{Fetcher: &fakeFetcher{}, ProfileFetcher: profileFetcher, Geocoder: geocoder})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(output.Extractions) != 0 || len(output.Pins) != 0 {
		t.Fatalf("extractions/pins = %d/%d, want 0/0 for identity mismatch", len(output.Extractions), len(output.Pins))
	}
	if len(geocoder.queries) != 0 {
		t.Errorf("geocoder queries = %v, want none after identity mismatch", geocoder.queries)
	}
	if stageStatus(output.Stages, api.FetchProfile) != api.StageStatusFailed {
		t.Errorf("fetch_profile should fail for identity mismatch: %+v", output.Stages)
	}
	stageSummary := ""
	for _, stage := range output.Stages {
		if stage.Name == api.FetchProfile {
			stageSummary = stage.Summary
		}
	}
	if !strings.Contains(stageSummary, "did not match caption") {
		t.Errorf("fetch_profile summary = %q, want identity mismatch reason", stageSummary)
	}
}

func TestRunBioIntersectionFallbackExtractionWithoutPinWhenGeocodeFails(t *testing.T) {
	captionText := "Try @loufastfood #ottawa"
	profileFetcher := &fakeProfileFetcher{profile: instagram.Profile{
		Handle:   "loufastfood",
		FullName: "Lou Fast Food",
		Bio:      "Family owned since 1987\n📍 Kent & Slater - Mon-Fri from 11-2pm",
	}}
	geocoder := &fakeGeocoder{err: geocode.ErrNoResult}

	output, err := Run(context.Background(), Input{
		Payload: api.SharePayload{Url: strPtr("https://www.instagram.com/p/LouNoPin/"), Text: &captionText},
	}, Deps{Fetcher: &fakeFetcher{}, ProfileFetcher: profileFetcher, Geocoder: geocoder})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if output.Status != api.SubmissionStatusFailed {
		t.Errorf("status = %q, want failed without pins", output.Status)
	}
	if len(output.Extractions) != 1 || len(output.Pins) != 0 {
		t.Fatalf("extractions/pins = %d/%d, want 1/0: %+v / %+v", len(output.Extractions), len(output.Pins), output.Extractions, output.Pins)
	}
	extraction := output.Extractions[0]
	if extraction.RestaurantName != "Lou Fast Food" || extraction.Address != "Kent & Slater, Ottawa" || extraction.EvidenceTypeUsed != api.EvidenceTypeLinkedProfile {
		t.Errorf("extraction = %+v", extraction)
	}
	if len(geocoder.queries) == 0 || !strings.Contains(strings.ToLower(geocoder.queries[0]), "kent / slater") {
		t.Errorf("geocoder queries = %v, want intersection query", geocoder.queries)
	}
}

func TestRunPrefetchesMultipleProfilesConcurrently(t *testing.T) {
	handles := []string{"spota", "spotb", "spotc", "spotd", "spote"}
	profiles := make(map[string]instagram.Profile, len(handles))
	for i, handle := range handles {
		profiles[handle] = instagram.Profile{
			Handle:   handle,
			FullName: fmt.Sprintf("Spot %c", 'A'+i),
			Bio:      fmt.Sprintf("%d King St, Toronto, ON M5H 2N2", 10*(i+1)),
		}
	}
	profileFetcher := &fakeProfileFetcher{profiles: profiles, delay: 25 * time.Millisecond}
	geocoder := &fakeGeocoder{handler: func(query string) (geocode.Location, error) {
		return geocode.Location{Latitude: 43.65, Longitude: -79.38, DisplayName: query, ConciseAddress: query}, nil
	}}
	captionText := "Try @spota @spotb @spotc @spotd @spote"

	output, err := Run(context.Background(), Input{
		Payload: api.SharePayload{Url: strPtr("https://www.instagram.com/p/ProfileParallel/"), Text: &captionText},
	}, Deps{Fetcher: &fakeFetcher{}, ProfileFetcher: profileFetcher, Geocoder: geocoder})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(output.Extractions) != len(handles) {
		t.Fatalf("extractions = %d, want %d: %+v", len(output.Extractions), len(handles), output.Extractions)
	}
	for i, handle := range handles {
		wantName := fmt.Sprintf("Spot %c", 'A'+i)
		if output.Extractions[i].RestaurantName != wantName {
			t.Errorf("extraction[%d] name = %q, want %q (handle %s)", i, output.Extractions[i].RestaurantName, wantName, handle)
		}
	}
	if profileFetcher.maxConcurrent < 2 || profileFetcher.maxConcurrent > maxProfileFetchConcurrency {
		t.Errorf("max concurrent profile fetches = %d, want 2..%d", profileFetcher.maxConcurrent, maxProfileFetchConcurrency)
	}
}

func TestRunWebsiteFetchesLocationPagesConcurrently(t *testing.T) {
	captionText := "See https://spot.example/"
	pages := map[string]website.Page{
		"https://spot.example/": {
			URL:   "https://spot.example/",
			Title: "Spot",
			Links: []string{"https://spot.example/locations/a", "https://spot.example/locations/b"},
		},
		"https://spot.example/locations/a": {
			URL:   "https://spot.example/locations/a",
			Title: "Spot",
			Text:  "10 King St, Toronto, ON M5H 2N2",
		},
		"https://spot.example/locations/b": {
			URL:   "https://spot.example/locations/b",
			Title: "Spot",
			Text:  "20 Queen St, Toronto, ON M5H 2N2",
		},
	}
	websiteFetcher := &fakeWebsiteFetcher{pages: pages, delay: 25 * time.Millisecond}
	geocoder := &fakeGeocoder{handler: func(query string) (geocode.Location, error) {
		return geocode.Location{Latitude: 43.65, Longitude: -79.38, DisplayName: query, ConciseAddress: query}, nil
	}}

	output, err := Run(context.Background(), Input{
		Payload: api.SharePayload{Url: strPtr("https://www.instagram.com/p/WebsiteParallel/"), Text: &captionText},
	}, Deps{Fetcher: &fakeFetcher{}, WebsiteFetcher: websiteFetcher, Geocoder: geocoder})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(output.Extractions) != 2 {
		t.Fatalf("extractions = %d, want 2: %+v", len(output.Extractions), output.Extractions)
	}
	if websiteFetcher.maxConcurrent < 2 || websiteFetcher.maxConcurrent > maxWebsiteFetchConcurrency {
		t.Errorf("max concurrent website fetches = %d, want 2..%d", websiteFetcher.maxConcurrent, maxWebsiteFetchConcurrency)
	}
}

func TestRunPlacesFallbackPlansConcurrently(t *testing.T) {
	captionText := "1. Wrong One\n2. Wrong Two"
	geocoder := &fakeGeocoder{err: geocode.ErrNoResult}
	placesSearcher := &fakePlacesSearcher{
		delay: 25 * time.Millisecond,
		handler: func(query string) ([]places.Place, error) {
			lower := strings.ToLower(query)
			switch {
			case strings.Contains(lower, "wrong one"):
				return []places.Place{{Name: "Wrong One", Address: "1 First St, Toronto, ON", Latitude: 43.65, Longitude: -79.38}}, nil
			case strings.Contains(lower, "wrong two"):
				return []places.Place{{Name: "Wrong Two", Address: "2 Second St, Toronto, ON", Latitude: 43.66, Longitude: -79.39}}, nil
			}
			return nil, nil
		},
	}

	output, err := Run(context.Background(), Input{
		Payload: api.SharePayload{Url: strPtr("https://www.instagram.com/p/PlacesParallel/"), Text: &captionText},
	}, Deps{Fetcher: &fakeFetcher{}, Geocoder: geocoder, Places: placesSearcher})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(output.Extractions) != 2 {
		t.Fatalf("extractions = %d, want 2: %+v", len(output.Extractions), output.Extractions)
	}
	if output.Extractions[0].RestaurantName != "Wrong One" || output.Extractions[1].RestaurantName != "Wrong Two" {
		t.Errorf("extractions order = %+v, want Wrong One then Wrong Two", output.Extractions)
	}
	if placesSearcher.maxConcurrent < 2 || placesSearcher.maxConcurrent > maxPlacesFetchConcurrency {
		t.Errorf("max concurrent Places searches = %d, want 2..%d", placesSearcher.maxConcurrent, maxPlacesFetchConcurrency)
	}
}

func assertStageNames(t *testing.T, stages []api.PipelineStage, want []api.StageName) {
	t.Helper()
	if len(stages) != len(want) {
		t.Fatalf("stage count = %d, want %d: %+v", len(stages), len(want), stages)
	}
	for i, stage := range stages {
		if stage.Name != want[i] {
			t.Errorf("stage[%d] = %q, want %q", i, stage.Name, want[i])
		}
	}
}

func stageStatus(stages []api.PipelineStage, name api.StageName) api.StageStatus {
	for _, stage := range stages {
		if stage.Name == name {
			return stage.Status
		}
	}
	return ""
}

func containsEvidence(profile []api.EvidenceType, evidence api.EvidenceType) bool {
	for _, existing := range profile {
		if existing == evidence {
			return true
		}
	}
	return false
}
