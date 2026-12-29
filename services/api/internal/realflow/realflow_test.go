package realflow

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/api"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/geocode"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/instagram"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/website"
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
	handler  func(query string) (geocode.Location, error)
	called   bool
	queries  []string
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
	profile instagram.Profile
	err     error
	called  bool
	handles []string
}

func (f *fakeProfileFetcher) FetchProfile(_ context.Context, handle string) (instagram.Profile, error) {
	f.called = true
	f.handles = append(f.handles, handle)
	return f.profile, f.err
}

type fakeWebsiteFetcher struct {
	page   website.Page
	err    error
	called bool
	urls   []string
}

func (f *fakeWebsiteFetcher) FetchPage(_ context.Context, rawURL string) (website.Page, error) {
	f.called = true
	f.urls = append(f.urls, rawURL)
	return f.page, f.err
}

func strPtr(v string) *string { return &v }

func TestRunFetchesCaptionExtractsAndGeocodesRealShare(t *testing.T) {
	caption := "Lunch at Joe's Pizza, 7 Carmine St, New York, NY 10014"
	fetcher := &fakeFetcher{caption: caption}
	geocoder := &fakeGeocoder{location: geocode.Location{Latitude: 40.730556, Longitude: -74.00249, DisplayName: "Joe's Pizza"}}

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
	if output.Extraction != nil || output.Pin != nil {
		t.Errorf("extraction/pin = %v/%v, want nil", output.Extraction, output.Pin)
	}
	if geocoder.called {
		t.Error("geocoder should not be called when no tier has a candidate")
	}
	assertStageNames(t, output.Stages, []api.StageName{
		api.Capture, api.FetchCaption, api.ClassifyEvidence, api.ExtractCandidate,
		api.FetchProfile, api.FetchWebsite, api.SearchNameCity,
		api.ResolveRestaurant, api.Geocode, api.CreatePin,
	})
	last := output.Stages[len(output.Stages)-1]
	if last.Name != api.CreatePin || last.Status != api.StageStatusSkipped || last.Source != api.ProvenanceReal {
		t.Errorf("last stage = %+v, want skipped real create_pin", last)
	}
	if stageStatus(output.Stages, api.ExtractCandidate) != api.StageStatusFailed {
		t.Errorf("extract_candidate not failed: %+v", output.Stages)
	}
	if stageStatus(output.Stages, api.SearchNameCity) != api.StageStatusSkipped {
		t.Errorf("search_name_city should be skipped when no name: %+v", output.Stages)
	}
}

func TestRunGeocodeFailureKeepsExtractionButNoPin(t *testing.T) {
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
	if output.Extraction == nil || output.Extraction.RestaurantName != "Joe's Pizza" {
		t.Errorf("extraction = %+v, want Joe's Pizza", output.Extraction)
	}
	if output.Pin != nil {
		t.Errorf("pin = %+v, want nil", output.Pin)
	}
	if output.Mode != api.SubmissionModeReal {
		t.Errorf("mode = %q, want real", output.Mode)
	}
	if stageStatus(output.Stages, api.Geocode) != api.StageStatusFailed {
		t.Errorf("geocode stage should be failed: %+v", output.Stages)
	}
	if stageStatus(output.Stages, api.CreatePin) != api.StageStatusSkipped {
		t.Errorf("create_pin status should be skipped: %+v", output.Stages)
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
	if output.Status != api.SubmissionStatusResolved || output.Mode != api.SubmissionModeReal {
		t.Fatalf("status/mode = %q/%q, want resolved/real", output.Status, output.Mode)
	}
	if !profileFetcher.called || len(profileFetcher.handles) != 1 || profileFetcher.handles[0] != "jssteakfrites" {
		t.Errorf("profile fetcher handles = %v", profileFetcher.handles)
	}
	if websiteFetcher.called {
		t.Error("website fetcher should not run when tier 1 resolves")
	}
	if len(geocoder.queries) != 1 || !strings.Contains(strings.ToLower(geocoder.queries[0]), "577 college st") || !strings.Contains(strings.ToLower(geocoder.queries[0]), "toronto") {
		t.Errorf("geocoder queries = %v, want address + toronto hint", geocoder.queries)
	}
	if output.Extraction == nil {
		t.Fatal("extraction is nil")
	}
	if output.Extraction.RestaurantName != "J's Steak Frites" {
		t.Errorf("restaurantName = %q, want J's Steak Frites", output.Extraction.RestaurantName)
	}
	if output.Extraction.EvidenceTypeUsed != api.EvidenceTypeLinkedProfile || output.Extraction.Source != api.ProvenanceReal {
		t.Errorf("evidence/source = %q/%q", output.Extraction.EvidenceTypeUsed, output.Extraction.Source)
	}
	if output.Extraction.Address != "577 College Street, Toronto, Ontario M6G 1B2" {
		t.Errorf("address = %q, want concise geocoded Toronto address", output.Extraction.Address)
	}
	if output.Pin == nil || output.Pin.Label != "J's Steak Frites" || output.Pin.Address != "577 College Street, Toronto, Ontario M6G 1B2" || output.Pin.Latitude != 43.6552526 {
		t.Errorf("pin = %+v", output.Pin)
	}
	if stageStatus(output.Stages, api.FetchProfile) != api.StageStatusSucceeded {
		t.Errorf("fetch_profile not succeeded: %+v", output.Stages)
	}
	if stageStatus(output.Stages, api.FetchWebsite) != api.StageStatusSkipped || stageStatus(output.Stages, api.SearchNameCity) != api.StageStatusSkipped {
		t.Errorf("tiers 2/3 should be skipped: %+v", output.Stages)
	}
	if !reflect.DeepEqual(output.EvidenceProfile, []api.EvidenceType{api.EvidenceTypeCaption, api.EvidenceTypeLinkedProfile}) {
		t.Errorf("evidence profile = %v", output.EvidenceProfile)
	}
}

func TestRunTier2WebsiteScrapeResolvesAddress(t *testing.T) {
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
	if output.Status != api.SubmissionStatusResolved {
		t.Fatalf("status = %q, want resolved; stages=%+v", output.Status, output.Stages)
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
	if output.Extraction == nil ||
		output.Extraction.RestaurantName != "Some Place" ||
		output.Extraction.Address != "123 Queen St W, Toronto, ON M5H 2N2" ||
		output.Extraction.EvidenceTypeUsed != api.EvidenceTypeWebsite {
		t.Errorf("extraction = %+v", output.Extraction)
	}
	if !containsEvidence(output.EvidenceProfile, api.EvidenceTypeWebsite) {
		t.Errorf("evidence profile = %v, want website", output.EvidenceProfile)
	}
}

func TestRunTier3NameCitySearchAcceptsTopResult(t *testing.T) {
	captionText := "Dinner at @someplace #toronto"
	profileFetcher := &fakeProfileFetcher{profile: instagram.Profile{Handle: "someplace", FullName: "Some Place"}}
	geocoder := &fakeGeocoder{location: geocode.Location{
		Latitude:       43.65,
		Longitude:      -79.38,
		DisplayName:    "Some Place, 99 King St W, Toronto, ON",
		ConciseAddress: "99 King St W, Toronto, Ontario M5H 2N2",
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
	if output.Status != api.SubmissionStatusResolved {
		t.Fatalf("status = %q, want resolved; stages=%+v", output.Status, output.Stages)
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
	if output.Extraction == nil ||
		output.Extraction.RestaurantName != "Some Place" ||
		output.Extraction.Address != "99 King St W, Toronto, Ontario M5H 2N2" ||
		output.Extraction.EvidenceTypeUsed != api.EvidenceTypeNameCitySearch {
		t.Errorf("extraction = %+v", output.Extraction)
	}
	if !containsEvidence(output.EvidenceProfile, api.EvidenceTypeNameCitySearch) {
		t.Errorf("evidence profile = %v, want name_city_search", output.EvidenceProfile)
	}
	if output.Pin == nil || output.Pin.Label != "Some Place" {
		t.Errorf("pin = %+v", output.Pin)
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
	if output.Extraction != nil || output.Pin != nil {
		t.Errorf("extraction/pin = %v/%v, want nil", output.Extraction, output.Pin)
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
