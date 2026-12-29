package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/api"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/fixtures"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/geocode"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/instagram"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/store"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/website"
)

const repoFixturesDir = "../../../../fixtures"

func newTestServer(t *testing.T, storePath string, opts ...Option) (*httptest.Server, *fixtures.Catalog) {
	t.Helper()
	catalog, err := fixtures.Load(repoFixturesDir)
	if err != nil {
		t.Fatalf("fixtures.Load() error = %v", err)
	}
	if storePath == "" {
		storePath = filepath.Join(t.TempDir(), "submissions.json")
	}
	st, err := store.New(storePath)
	if err != nil {
		t.Fatalf("store.New() error = %v", err)
	}
	server := New(catalog, st, opts...)
	server.now = func() time.Time { return time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC) }
	ts := httptest.NewServer(NewHandler(server))
	t.Cleanup(ts.Close)
	return ts, catalog
}

func doJSONRequest(t *testing.T, method, url string, body any) (*http.Response, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, data
}

func TestListFixtures(t *testing.T) {
	ts, _ := newTestServer(t, "")
	resp, data := doJSONRequest(t, http.MethodGet, ts.URL+"/v1/fixtures", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", resp.StatusCode, data)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	var list api.FixtureList
	if err := json.Unmarshal(data, &list); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(list.Fixtures) != 6 {
		t.Fatalf("fixtures len = %d, want 6", len(list.Fixtures))
	}
}

func TestGetFixtureMedia(t *testing.T) {
	ts, _ := newTestServer(t, "")

	resp, data := doJSONRequest(t, http.MethodGet, ts.URL+"/v1/fixtures/image-only/media/storefront.png", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/octet-stream" {
		t.Errorf("Content-Type = %q, want application/octet-stream", ct)
	}
	if !bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
		t.Errorf("returned media is not a PNG")
	}
	if resp.Header.Get("Content-Length") == "" {
		t.Error("Content-Length header is empty")
	}

	resp, data = doJSONRequest(t, http.MethodGet, ts.URL+"/v1/fixtures/image-only/media/missing.png", nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("missing media status = %d, want 404", resp.StatusCode)
	}
	assertErrorCode(t, data, "not_found")
}

func TestCreateListAndGetSubmission(t *testing.T) {
	ts, catalog := newTestServer(t, "")
	fx, ok := catalog.Get("linked-profile")
	if !ok {
		t.Fatal("linked-profile fixture missing")
	}

	resp, data := doJSONRequest(t, http.MethodPost, ts.URL+"/v1/submissions", api.CreateSubmissionRequest{
		Payload:    fx.Payload,
		Simulation: &api.SimulationInput{FixtureId: fx.Id},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST status = %d, want 201; body=%s", resp.StatusCode, data)
	}

	var created api.Submission
	if err := json.Unmarshal(data, &created); err != nil {
		t.Fatalf("decode submission: %v", err)
	}
	if created.Id.String() == "" {
		t.Error("created submission id is empty")
	}
	if created.CreatedAt.IsZero() {
		t.Error("created submission createdAt is zero")
	}
	if created.Status != api.SubmissionStatusResolved || created.Mode != api.SubmissionModeMock {
		t.Errorf("status/mode = %q/%q, want resolved/mock", created.Status, created.Mode)
	}
	if len(created.Extractions) != len(fx.ExpectedExtractions) || created.Extractions[0] != fx.ExpectedExtractions[0] {
		t.Errorf("extractions = %+v, want %+v", created.Extractions, fx.ExpectedExtractions)
	}
	if len(created.Pins) != len(fx.ExpectedPins) || created.Pins[0] != fx.ExpectedPins[0] {
		t.Errorf("pins = %+v, want %+v", created.Pins, fx.ExpectedPins)
	}
	if len(created.Stages) != 6 {
		t.Errorf("stages len = %d, want 6", len(created.Stages))
	}
	for _, stage := range created.Stages {
		if stage.Source != api.ProvenanceMock {
			t.Errorf("stage %q source = %q, want mock", stage.Name, stage.Source)
		}
	}
	if len(created.Extractions) != 1 || created.Extractions[0].Source != api.ProvenanceMock {
		t.Errorf("extraction source = %+v, want mock", created.Extractions)
	}
	if len(created.PayloadTypes) == 0 {
		t.Error("payloadTypes is empty")
	}

	resp, data = doJSONRequest(t, http.MethodGet, ts.URL+"/v1/submissions/"+created.Id.String(), nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET submission status = %d, want 200", resp.StatusCode)
	}
	var fetched api.Submission
	if err := json.Unmarshal(data, &fetched); err != nil {
		t.Fatalf("decode fetched submission: %v", err)
	}
	if fetched.Id != created.Id {
		t.Errorf("fetched id = %s, want %s", fetched.Id, created.Id)
	}

	resp, data = doJSONRequest(t, http.MethodGet, ts.URL+"/v1/submissions", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET submissions status = %d, want 200", resp.StatusCode)
	}
	var list api.SubmissionList
	if err := json.Unmarshal(data, &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(list.Submissions) != 1 || list.Submissions[0].Id != created.Id {
		t.Fatalf("submission list = %+v, want one created submission", list.Submissions)
	}
}

func TestCreateSubmissionWithEditedPayloadAndProfileOverride(t *testing.T) {
	ts, catalog := newTestServer(t, "")
	fx, ok := catalog.Get("image-only")
	if !ok {
		t.Fatal("image-only fixture missing")
	}
	text := "Edited caption from simulator"
	profile := []api.EvidenceType{api.EvidenceTypeCaption, api.EvidenceTypeImage}
	resp, data := doJSONRequest(t, http.MethodPost, ts.URL+"/v1/submissions", api.CreateSubmissionRequest{
		Payload: api.SharePayload{
			Text:  &text,
			Media: fx.Payload.Media,
		},
		Simulation: &api.SimulationInput{FixtureId: fx.Id, EvidenceProfile: &profile},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body=%s", resp.StatusCode, data)
	}
	var created api.Submission
	if err := json.Unmarshal(data, &created); err != nil {
		t.Fatal(err)
	}
	if created.Payload.Text == nil || *created.Payload.Text != text {
		t.Errorf("payload text = %v, want %q", created.Payload.Text, text)
	}
	if created.Payload.Url != nil {
		t.Errorf("payload url = %v, want nil", created.Payload.Url)
	}
	wantPayloadTypes := []api.PayloadType{api.PayloadTypeText, api.PayloadTypeImage}
	if len(created.PayloadTypes) != 2 || created.PayloadTypes[0] != wantPayloadTypes[0] || created.PayloadTypes[1] != wantPayloadTypes[1] {
		t.Errorf("payloadTypes = %v, want %v", created.PayloadTypes, wantPayloadTypes)
	}
	if len(created.EvidenceProfile) != 2 || created.EvidenceProfile[0] != api.EvidenceTypeCaption {
		t.Errorf("evidenceProfile = %v, want caption override", created.EvidenceProfile)
	}
}

func TestCreateSubmissionValidationErrors(t *testing.T) {
	ts, _ := newTestServer(t, "")

	tests := []struct {
		name     string
		body     any
		wantCode string
	}{
		{
			name:     "real mode missing URL",
			body:     api.CreateSubmissionRequest{Payload: api.SharePayload{Text: strPtr("hello")}},
			wantCode: "invalid_payload",
		},
		{
			name: "blank fixture id",
			body: api.CreateSubmissionRequest{
				Payload:    api.SharePayload{Text: strPtr("hello")},
				Simulation: &api.SimulationInput{FixtureId: "   "},
			},
			wantCode: "missing_fixture",
		},
		{
			name: "unknown fixture",
			body: api.CreateSubmissionRequest{
				Payload:    api.SharePayload{Text: strPtr("hello")},
				Simulation: &api.SimulationInput{FixtureId: "nope"},
			},
			wantCode: "unknown_fixture",
		},
		{
			name: "empty payload",
			body: api.CreateSubmissionRequest{
				Payload:    api.SharePayload{},
				Simulation: &api.SimulationInput{FixtureId: "caption-address"},
			},
			wantCode: "empty_payload",
		},
		{
			name: "invalid url",
			body: api.CreateSubmissionRequest{
				Payload:    api.SharePayload{Url: strPtr("not a url")},
				Simulation: &api.SimulationInput{FixtureId: "caption-address"},
			},
			wantCode: "invalid_payload",
		},
		{
			name: "unknown media asset",
			body: api.CreateSubmissionRequest{
				Payload: api.SharePayload{Media: &[]api.MediaRef{{
					Kind:           api.MediaKindImage,
					FixtureAssetId: "missing.png",
				}}},
				Simulation: &api.SimulationInput{FixtureId: "image-only"},
			},
			wantCode: "invalid_payload",
		},
		{
			name: "invalid evidence profile",
			body: api.CreateSubmissionRequest{
				Payload: api.SharePayload{Text: strPtr("hello")},
				Simulation: &api.SimulationInput{
					FixtureId:       "caption-address",
					EvidenceProfile: &[]api.EvidenceType{"telepathy"},
				},
			},
			wantCode: "invalid_evidence_profile",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, data := doJSONRequest(t, http.MethodPost, ts.URL+"/v1/submissions", tt.body)
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body=%s", resp.StatusCode, data)
			}
			assertErrorCode(t, data, tt.wantCode)
		})
	}
}

func TestCreateSubmissionMalformedJSON(t *testing.T) {
	ts, _ := newTestServer(t, "")
	req, err := http.NewRequest(http.MethodPost, ts.URL+"/v1/submissions", strings.NewReader("{not json"))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", resp.StatusCode, data)
	}
	assertErrorCode(t, data, "invalid_request")
}

func TestGetSubmissionNotFound(t *testing.T) {
	ts, _ := newTestServer(t, "")
	resp, data := doJSONRequest(t, http.MethodGet, ts.URL+"/v1/submissions/00000000-0000-0000-0000-000000000000", nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", resp.StatusCode)
	}
	assertErrorCode(t, data, "not_found")
}

func TestSubmissionsPersistAcrossStoreRestart(t *testing.T) {
	storePath := filepath.Join(t.TempDir(), "submissions.json")
	ts, catalog := newTestServer(t, storePath)
	fx, _ := catalog.Get("caption-address")

	resp, data := doJSONRequest(t, http.MethodPost, ts.URL+"/v1/submissions", api.CreateSubmissionRequest{
		Payload:    fx.Payload,
		Simulation: &api.SimulationInput{FixtureId: fx.Id},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST status = %d, want 201; body=%s", resp.StatusCode, data)
	}
	var created api.Submission
	if err := json.Unmarshal(data, &created); err != nil {
		t.Fatal(err)
	}
	ts.Close()

	restarted, _ := newTestServer(t, storePath)
	resp, data = doJSONRequest(t, http.MethodGet, restarted.URL+"/v1/submissions", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("restarted list status = %d, want 200", resp.StatusCode)
	}
	var list api.SubmissionList
	if err := json.Unmarshal(data, &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Submissions) != 1 || list.Submissions[0].Id != created.Id {
		t.Fatalf("restarted list = %+v, want the persisted submission", list.Submissions)
	}
}

func TestListSubmissionsReturnsEmptyArray(t *testing.T) {
	ts, _ := newTestServer(t, "")
	resp, data := doJSONRequest(t, http.MethodGet, ts.URL+"/v1/submissions", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if strings.TrimSpace(string(data)) != `{"submissions":[]}` {
		t.Errorf("body = %s, want empty submissions array", data)
	}
}

func TestClearSubmissionsRemovesAllStoredSubmissionsAndPins(t *testing.T) {
	storePath := filepath.Join(t.TempDir(), "submissions.json")
	fetcher := &fakeFetcher{}
	ts, catalog := newTestServer(t, storePath, WithFetcher(fetcher))
	fx, ok := catalog.Get("caption-address")
	if !ok {
		t.Fatal("caption-address fixture missing")
	}
	var created api.Submission
	for i := 0; i < 2; i++ {
		resp, data := doJSONRequest(t, http.MethodPost, ts.URL+"/v1/submissions", api.CreateSubmissionRequest{
			Payload:    fx.Payload,
			Simulation: &api.SimulationInput{FixtureId: fx.Id},
		})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("POST[%d] status = %d, want 201; body=%s", i, resp.StatusCode, data)
		}
		if err := json.Unmarshal(data, &created); err != nil {
			t.Fatal(err)
		}
	}

	resp, data := doJSONRequest(t, http.MethodDelete, ts.URL+"/v1/submissions", nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE status = %d, want 204; body=%s", resp.StatusCode, data)
	}
	if len(data) != 0 {
		t.Errorf("DELETE body = %q, want empty", data)
	}
	if fetcher.cacheCleared != 1 {
		t.Errorf("fetcher cache cleared %d times, want 1", fetcher.cacheCleared)
	}

	resp, data = doJSONRequest(t, http.MethodGet, ts.URL+"/v1/submissions", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET list status = %d, want 200", resp.StatusCode)
	}
	if strings.TrimSpace(string(data)) != `{"submissions":[]}` {
		t.Errorf("GET list body = %s, want empty submissions", data)
	}
	resp, _ = doJSONRequest(t, http.MethodGet, ts.URL+"/v1/submissions/"+created.Id.String(), nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("GET cleared submission status = %d, want 404", resp.StatusCode)
	}

	ts.Close()
	restarted, _ := newTestServer(t, storePath)
	resp, data = doJSONRequest(t, http.MethodGet, restarted.URL+"/v1/submissions", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("restarted list status = %d, want 200", resp.StatusCode)
	}
	if strings.TrimSpace(string(data)) != `{"submissions":[]}` {
		t.Errorf("restarted list body = %s, want cleared store persisted", data)
	}
}

func assertErrorCode(t *testing.T, data []byte, wantCode string) {
	t.Helper()
	var errResp api.ErrorResponse
	if err := json.Unmarshal(data, &errResp); err != nil {
		t.Fatalf("decode error response %q: %v", data, err)
	}
	if errResp.Error.Code != wantCode {
		t.Errorf("error code = %q, want %q (message=%q)", errResp.Error.Code, wantCode, errResp.Error.Message)
	}
	if errResp.Error.Message == "" {
		t.Error("error message is empty")
	}
}

func strPtr(v string) *string { return &v }

type fakeFetcher struct {
	caption      string
	author       string
	err          error
	calls        int
	lastURL      string
	cacheCleared int
}

func (f *fakeFetcher) FetchPost(_ context.Context, rawURL string) (instagram.PostContent, error) {
	f.calls++
	f.lastURL = rawURL
	return instagram.PostContent{Caption: f.caption, AuthorHandle: f.author}, f.err
}

func (f *fakeFetcher) ClearCache() {
	f.cacheCleared++
}

type fakeGeocoder struct {
	location geocode.Location
	err      error
	calls    int
	lastAddr string
}

func (g *fakeGeocoder) Geocode(_ context.Context, address string) (geocode.Location, error) {
	g.calls++
	g.lastAddr = address
	return g.location, g.err
}

func TestRealSubmissionFetchExtractGeocodeSuccess(t *testing.T) {
	fetcher := &fakeFetcher{caption: "Lunch at Joe's Pizza, 7 Carmine St, New York, NY 10014"}
	geocoder := &fakeGeocoder{location: geocode.Location{Latitude: 40.730556, Longitude: -74.00249}}
	ts, _ := newTestServer(t, "", WithFetcher(fetcher), WithGeocoder(geocoder))

	resp, data := doJSONRequest(t, http.MethodPost, ts.URL+"/v1/submissions", api.CreateSubmissionRequest{
		Payload: api.SharePayload{Url: strPtr("https://instagram.com/reel/AbC_1/?igsh=x")},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body=%s", resp.StatusCode, data)
	}
	var created api.Submission
	if err := json.Unmarshal(data, &created); err != nil {
		t.Fatalf("decode submission: %v", err)
	}
	if created.Mode != api.SubmissionModeReal || created.Status != api.SubmissionStatusResolved {
		t.Errorf("mode/status = %q/%q, want real/resolved", created.Mode, created.Status)
	}
	if created.Payload.Url == nil || *created.Payload.Url != "https://www.instagram.com/reel/AbC_1/" {
		t.Errorf("payload URL = %v", created.Payload.Url)
	}
	if created.Payload.Text == nil || *created.Payload.Text != fetcher.caption {
		t.Errorf("payload text = %v, want fetched caption", created.Payload.Text)
	}
	if len(created.PayloadTypes) != 2 || created.PayloadTypes[0] != api.PayloadTypeUrl || created.PayloadTypes[1] != api.PayloadTypeText {
		t.Errorf("payloadTypes = %v", created.PayloadTypes)
	}
	if len(created.EvidenceProfile) != 1 || created.EvidenceProfile[0] != api.EvidenceTypeCaption {
		t.Errorf("evidenceProfile = %v", created.EvidenceProfile)
	}
	wantStages := []api.StageName{
		api.Capture, api.FetchCaption, api.ClassifyEvidence, api.ExtractCandidate,
		api.FetchProfile, api.FetchWebsite, api.SearchNameCity,
		api.ResolveRestaurant, api.Geocode, api.CreatePin,
	}
	if len(created.Stages) != len(wantStages) {
		t.Fatalf("stages len = %d, want %d", len(created.Stages), len(wantStages))
	}
	for i, stage := range created.Stages {
		wantStatus := api.StageStatusSucceeded
		switch stage.Name {
		case api.FetchProfile, api.FetchWebsite, api.SearchNameCity:
			wantStatus = api.StageStatusSkipped
		}
		if stage.Name != wantStages[i] || stage.Status != wantStatus || stage.Source != api.ProvenanceReal {
			t.Errorf("stage[%d] = %+v, want %q %q real", i, stage, wantStages[i], wantStatus)
		}
	}
	wantExtraction := api.ExtractionResult{
		RestaurantName:   "Joe's Pizza",
		Address:          "7 Carmine St, New York, NY 10014",
		EvidenceTypeUsed: api.EvidenceTypeCaption,
		Source:           api.ProvenanceReal,
	}
	if len(created.Extractions) != 1 || created.Extractions[0] != wantExtraction {
		t.Errorf("extraction = %+v, want %+v", created.Extractions, wantExtraction)
	}
	if len(created.Pins) != 1 || created.Pins[0].Label != "Joe's Pizza" || created.Pins[0].Latitude != 40.730556 || created.Pins[0].Longitude != -74.00249 {
		t.Errorf("pin = %+v", created.Pins)
	}
	if fetcher.calls != 1 || fetcher.lastURL != "https://www.instagram.com/reel/AbC_1/" {
		t.Errorf("fetcher calls=%d lastURL=%q", fetcher.calls, fetcher.lastURL)
	}
	if geocoder.calls != 1 || geocoder.lastAddr != "7 Carmine St, New York, NY 10014" {
		t.Errorf("geocoder calls=%d lastAddr=%q", geocoder.calls, geocoder.lastAddr)
	}

	resp, data = doJSONRequest(t, http.MethodGet, ts.URL+"/v1/submissions", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET list status = %d", resp.StatusCode)
	}
	var list api.SubmissionList
	if err := json.Unmarshal(data, &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Submissions) != 1 || list.Submissions[0].Id != created.Id {
		t.Errorf("stored submissions = %+v", list.Submissions)
	}
}

func TestRealSubmissionManualCaptionSkipsFetch(t *testing.T) {
	fetcher := &fakeFetcher{err: errFakeFetch}
	geocoder := &fakeGeocoder{location: geocode.Location{Latitude: 43.65, Longitude: -79.38}}
	ts, _ := newTestServer(t, "", WithFetcher(fetcher), WithGeocoder(geocoder))
	manual := "Dinner at Pai Northern Thai Kitchen, 18 Duncan St, Toronto, ON M5H 3G8"

	resp, data := doJSONRequest(t, http.MethodPost, ts.URL+"/v1/submissions", api.CreateSubmissionRequest{
		Payload: api.SharePayload{
			Url:  strPtr("https://www.instagram.com/p/Manual1/"),
			Text: &manual,
		},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body=%s", resp.StatusCode, data)
	}
	var created api.Submission
	if err := json.Unmarshal(data, &created); err != nil {
		t.Fatal(err)
	}
	if fetcher.calls != 0 {
		t.Errorf("fetcher called %d times, want 0", fetcher.calls)
	}
	if created.Status != api.SubmissionStatusResolved || created.Mode != api.SubmissionModeReal {
		t.Errorf("status/mode = %q/%q", created.Status, created.Mode)
	}
	if len(created.Stages) < 2 || created.Stages[1].Name != api.FetchCaption || created.Stages[1].Status != api.StageStatusSkipped || created.Stages[1].Source != api.ProvenanceReal {
		t.Errorf("fetch stage = %+v, want skipped real", created.Stages)
	}
	if len(created.Extractions) != 1 || created.Extractions[0].RestaurantName != "Pai Northern Thai Kitchen" {
		t.Errorf("extraction = %+v", created.Extractions)
	}
	if len(created.Pins) != 1 || created.Pins[0].Latitude != 43.65 {
		t.Errorf("pin = %+v", created.Pins)
	}
}

type staticError string

func (e staticError) Error() string { return string(e) }

var errFakeFetch = staticError("fetch blocked")

func TestRealSubmissionFetchFailureReturns502AndStoresNothing(t *testing.T) {
	fetcher := &fakeFetcher{err: errFakeFetch}
	geocoder := &fakeGeocoder{}
	ts, _ := newTestServer(t, "", WithFetcher(fetcher), WithGeocoder(geocoder))

	resp, data := doJSONRequest(t, http.MethodPost, ts.URL+"/v1/submissions", api.CreateSubmissionRequest{
		Payload: api.SharePayload{Url: strPtr("https://www.instagram.com/p/AbC123/")},
	})
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502; body=%s", resp.StatusCode, data)
	}
	assertErrorCode(t, data, "caption_fetch_failed")
	if geocoder.calls != 0 {
		t.Error("geocoder should not be called when caption fetch fails")
	}

	resp, data = doJSONRequest(t, http.MethodGet, ts.URL+"/v1/submissions", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET list status = %d", resp.StatusCode)
	}
	var list api.SubmissionList
	if err := json.Unmarshal(data, &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Submissions) != 0 {
		t.Errorf("stored submissions = %d, want 0", len(list.Submissions))
	}
}

func TestRealSubmissionValidationErrors(t *testing.T) {
	fetcher := &fakeFetcher{}
	geocoder := &fakeGeocoder{}
	ts, _ := newTestServer(t, "", WithFetcher(fetcher), WithGeocoder(geocoder))

	tests := []struct {
		name     string
		payload  api.SharePayload
		wantCode string
	}{
		{
			name:     "missing URL",
			payload:  api.SharePayload{Text: strPtr("caption only")},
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
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, data := doJSONRequest(t, http.MethodPost, ts.URL+"/v1/submissions", api.CreateSubmissionRequest{Payload: tt.payload})
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body=%s", resp.StatusCode, data)
			}
			assertErrorCode(t, data, tt.wantCode)
		})
	}
	if fetcher.calls != 0 || geocoder.calls != 0 {
		t.Errorf("external calls fetcher=%d geocoder=%d, want 0", fetcher.calls, geocoder.calls)
	}
}

func TestRealSubmissionExtractionFailureStoredFailed(t *testing.T) {
	fetcher := &fakeFetcher{caption: "Lunch at Joe's Pizza — no address here"}
	geocoder := &fakeGeocoder{}
	ts, _ := newTestServer(t, "", WithFetcher(fetcher), WithGeocoder(geocoder))

	resp, data := doJSONRequest(t, http.MethodPost, ts.URL+"/v1/submissions", api.CreateSubmissionRequest{
		Payload: api.SharePayload{Url: strPtr("https://www.instagram.com/p/NoAddr/")},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body=%s", resp.StatusCode, data)
	}
	var created api.Submission
	if err := json.Unmarshal(data, &created); err != nil {
		t.Fatal(err)
	}
	if created.Status != api.SubmissionStatusFailed || created.Mode != api.SubmissionModeReal {
		t.Errorf("status/mode = %q/%q, want failed/real", created.Status, created.Mode)
	}
	if len(created.Extractions) != 0 || len(created.Pins) != 0 {
		t.Errorf("extractions/pins = %v/%v, want empty", created.Extractions, created.Pins)
	}
	if geocoder.calls != 0 {
		t.Error("geocoder should not be called when extraction fails")
	}
	foundFailed := false
	for _, stage := range created.Stages {
		if stage.Name == api.ExtractCandidate && stage.Status == api.StageStatusFailed && stage.Source == api.ProvenanceReal {
			foundFailed = true
		}
	}
	if !foundFailed {
		t.Errorf("extract_candidate failed stage missing: %+v", created.Stages)
	}
}

func TestRealSubmissionGeocodeFailureKeepsExtractionNoPin(t *testing.T) {
	fetcher := &fakeFetcher{caption: "Lunch at Joe's Pizza, 7 Carmine St, New York, NY 10014"}
	geocoder := &fakeGeocoder{err: geocode.ErrNoResult}
	ts, _ := newTestServer(t, "", WithFetcher(fetcher), WithGeocoder(geocoder))

	resp, data := doJSONRequest(t, http.MethodPost, ts.URL+"/v1/submissions", api.CreateSubmissionRequest{
		Payload: api.SharePayload{Url: strPtr("https://www.instagram.com/p/GeoFail/")},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body=%s", resp.StatusCode, data)
	}
	var created api.Submission
	if err := json.Unmarshal(data, &created); err != nil {
		t.Fatal(err)
	}
	if created.Status != api.SubmissionStatusFailed || created.Mode != api.SubmissionModeReal {
		t.Errorf("status/mode = %q/%q, want failed/real", created.Status, created.Mode)
	}
	if len(created.Extractions) != 1 || created.Extractions[0].Source != api.ProvenanceReal {
		t.Errorf("extraction = %+v, want real extraction", created.Extractions)
	}
	if len(created.Pins) != 0 {
		t.Errorf("pins = %+v, want empty", created.Pins)
	}
	foundFailed := false
	for _, stage := range created.Stages {
		if stage.Name == api.Geocode && stage.Status == api.StageStatusFailed && stage.Source == api.ProvenanceReal {
			foundFailed = true
		}
	}
	if !foundFailed {
		t.Errorf("geocode failed stage missing: %+v", created.Stages)
	}
}

func TestRealSubmissionPersistsAcrossRestart(t *testing.T) {
	storePath := filepath.Join(t.TempDir(), "submissions.json")
	fetcher := &fakeFetcher{caption: "Lunch at Joe's Pizza, 7 Carmine St, New York, NY 10014"}
	geocoder := &fakeGeocoder{location: geocode.Location{Latitude: 40.730556, Longitude: -74.00249}}
	ts, _ := newTestServer(t, storePath, WithFetcher(fetcher), WithGeocoder(geocoder))

	resp, data := doJSONRequest(t, http.MethodPost, ts.URL+"/v1/submissions", api.CreateSubmissionRequest{
		Payload: api.SharePayload{Url: strPtr("https://www.instagram.com/p/Persist1/")},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST status = %d; body=%s", resp.StatusCode, data)
	}
	var created api.Submission
	if err := json.Unmarshal(data, &created); err != nil {
		t.Fatal(err)
	}
	ts.Close()

	restarted, _ := newTestServer(t, storePath, WithFetcher(fetcher), WithGeocoder(geocoder))
	resp, data = doJSONRequest(t, http.MethodGet, restarted.URL+"/v1/submissions", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("restart GET status = %d", resp.StatusCode)
	}
	var list api.SubmissionList
	if err := json.Unmarshal(data, &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Submissions) != 1 || list.Submissions[0].Id != created.Id || list.Submissions[0].Mode != api.SubmissionModeReal {
		t.Errorf("restarted submissions = %+v", list.Submissions)
	}
}

type fakeProfileFetcher struct {
	profile instagram.Profile
	err     error
	calls   int
	last    string
}

func (f *fakeProfileFetcher) FetchProfile(_ context.Context, handle string) (instagram.Profile, error) {
	f.calls++
	f.last = handle
	return f.profile, f.err
}

type fakeWebsiteFetcher struct {
	page  website.Page
	err   error
	calls int
	last  string
}

func (f *fakeWebsiteFetcher) FetchPage(_ context.Context, rawURL string) (website.Page, error) {
	f.calls++
	f.last = rawURL
	return f.page, f.err
}

func TestRealSubmissionDirectProfileURLResolves(t *testing.T) {
	fetcher := &fakeFetcher{err: errFakeFetch}
	profileFetcher := &fakeProfileFetcher{profile: instagram.Profile{
		Handle:   "lambosdeli",
		FullName: "Lambo’s Deli",
		Bio:      "From our deli to your belly\n📍 176 Bellwoods Ave.\nToronto, ON",
	}}
	geocoder := &fakeGeocoder{location: geocode.Location{
		Latitude:       43.6471,
		Longitude:      -79.4146,
		DisplayName:    "Lambo’s Deli & Grocery, 176, Bellwoods Avenue, Toronto, Ontario, M6J 2K6, Canada",
		ConciseAddress: "176 Bellwoods Avenue, Toronto, Ontario M6J 2K6",
	}}
	ts, _ := newTestServer(t, "",
		WithFetcher(fetcher),
		WithProfileFetcher(profileFetcher),
		WithGeocoder(geocoder),
	)

	resp, data := doJSONRequest(t, http.MethodPost, ts.URL+"/v1/submissions", api.CreateSubmissionRequest{
		Payload: api.SharePayload{Url: strPtr("https://www.instagram.com/lambosdeli/")},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body=%s", resp.StatusCode, data)
	}
	var created api.Submission
	if err := json.Unmarshal(data, &created); err != nil {
		t.Fatal(err)
	}
	if fetcher.calls != 0 {
		t.Errorf("caption fetcher calls = %d, want 0 for profile URL", fetcher.calls)
	}
	if profileFetcher.calls != 1 || profileFetcher.last != "lambosdeli" {
		t.Errorf("profile fetcher calls=%d last=%q, want lambosdeli", profileFetcher.calls, profileFetcher.last)
	}
	if created.Status != api.SubmissionStatusResolved || created.Mode != api.SubmissionModeReal {
		t.Errorf("status/mode = %q/%q, want resolved/real", created.Status, created.Mode)
	}
	if len(created.PayloadTypes) != 1 || created.PayloadTypes[0] != api.PayloadTypeUrl {
		t.Errorf("payloadTypes = %v, want [url]", created.PayloadTypes)
	}
	if len(created.Extractions) != 1 || created.Extractions[0].RestaurantName != "Lambo’s Deli" || created.Extractions[0].Address != "176 Bellwoods Avenue, Toronto, Ontario M6J 2K6" {
		t.Errorf("extractions = %+v", created.Extractions)
	}
	if len(created.Pins) != 1 || created.Pins[0].Label != "Lambo’s Deli" {
		t.Errorf("pins = %+v", created.Pins)
	}
	if len(created.EvidenceProfile) != 1 || created.EvidenceProfile[0] != api.EvidenceTypeLinkedProfile {
		t.Errorf("evidenceProfile = %v, want [linked_profile]", created.EvidenceProfile)
	}
	stageStatuses := map[api.StageName]api.StageStatus{}
	for _, stage := range created.Stages {
		stageStatuses[stage.Name] = stage.Status
	}
	if stageStatuses[api.FetchCaption] != api.StageStatusSkipped || stageStatuses[api.ExtractCandidate] != api.StageStatusSkipped || stageStatuses[api.FetchProfile] != api.StageStatusSucceeded {
		t.Errorf("stages = %+v, want skipped fetch_caption/extract_candidate and succeeded fetch_profile", created.Stages)
	}
}

func TestRealSubmissionTier1LinkedProfileResolves(t *testing.T) {
	captionText := "One of the best steaks at @jssteakfrites #torontofoodies #torontorestaurants"
	profileFetcher := &fakeProfileFetcher{profile: instagram.Profile{
		Handle:   "jssteakfrites",
		FullName: "J's Steak Frites",
		PostCaptions: []string{
			"We went to @jssteakfrites & they did not disappoint!\n\n📍577 College St.",
		},
	}}
	geocoder := &fakeGeocoder{location: geocode.Location{
		Latitude:       43.6552526,
		Longitude:      -79.4130886,
		DisplayName:    "J's, 577, College Street, Trinity-Bellwoods, Toronto, Ontario, M6G 1B2, Canada",
		ConciseAddress: "577 College Street, Toronto, Ontario M6G 1B2",
	}}
	ts, _ := newTestServer(t, "",
		WithProfileFetcher(profileFetcher),
		WithGeocoder(geocoder),
	)

	resp, data := doJSONRequest(t, http.MethodPost, ts.URL+"/v1/submissions", api.CreateSubmissionRequest{
		Payload: api.SharePayload{
			Url:  strPtr("https://www.instagram.com/p/DhOpK6Yskz7/"),
			Text: &captionText,
		},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body=%s", resp.StatusCode, data)
	}
	var created api.Submission
	if err := json.Unmarshal(data, &created); err != nil {
		t.Fatal(err)
	}
	if created.Mode != api.SubmissionModeReal || created.Status != api.SubmissionStatusResolved {
		t.Errorf("mode/status = %q/%q, want real/resolved", created.Mode, created.Status)
	}
	if len(created.Extractions) != 1 ||
		created.Extractions[0].RestaurantName != "J's Steak Frites" ||
		created.Extractions[0].Address != "577 College Street, Toronto, Ontario M6G 1B2" ||
		created.Extractions[0].EvidenceTypeUsed != api.EvidenceTypeLinkedProfile ||
		created.Extractions[0].Source != api.ProvenanceReal {
		t.Errorf("extraction = %+v", created.Extractions)
	}
	if len(created.Pins) != 1 || created.Pins[0].Label != "J's Steak Frites" || created.Pins[0].Address != "577 College Street, Toronto, Ontario M6G 1B2" || created.Pins[0].Latitude != 43.6552526 {
		t.Errorf("pin = %+v", created.Pins)
	}
	if profileFetcher.calls != 1 || profileFetcher.last != "jssteakfrites" {
		t.Errorf("profile fetcher calls=%d last=%q", profileFetcher.calls, profileFetcher.last)
	}
	if geocoder.calls != 1 || !strings.Contains(strings.ToLower(geocoder.lastAddr), "577 college st") || !strings.Contains(strings.ToLower(geocoder.lastAddr), "toronto") {
		t.Errorf("geocoder calls=%d lastAddr=%q", geocoder.calls, geocoder.lastAddr)
	}
	stageStatuses := map[api.StageName]api.StageStatus{}
	for _, stage := range created.Stages {
		stageStatuses[stage.Name] = stage.Status
	}
	if stageStatuses[api.FetchProfile] != api.StageStatusSucceeded ||
		stageStatuses[api.FetchWebsite] != api.StageStatusSkipped ||
		stageStatuses[api.SearchNameCity] != api.StageStatusSkipped {
		t.Errorf("tier stages = %+v", created.Stages)
	}
	if len(created.EvidenceProfile) != 2 ||
		created.EvidenceProfile[0] != api.EvidenceTypeCaption ||
		created.EvidenceProfile[1] != api.EvidenceTypeLinkedProfile {
		t.Errorf("evidenceProfile = %v", created.EvidenceProfile)
	}
}

func TestRealSubmissionWebsiteTierUsesInjectedFetcher(t *testing.T) {
	captionText := "Menu: https://restaurant.example/menu"
	websiteFetcher := &fakeWebsiteFetcher{page: website.Page{
		URL:   "https://restaurant.example/menu",
		Title: "Some Place | Toronto",
		Text:  "Visit Some Place at 123 Queen St W, Toronto, ON M5H 2N2",
	}}
	geocoder := &fakeGeocoder{location: geocode.Location{Latitude: 43.65, Longitude: -79.38, DisplayName: "123 Queen St W, Toronto, ON M5H 2N2"}}
	ts, _ := newTestServer(t, "", WithWebsiteFetcher(websiteFetcher), WithGeocoder(geocoder))

	resp, data := doJSONRequest(t, http.MethodPost, ts.URL+"/v1/submissions", api.CreateSubmissionRequest{
		Payload: api.SharePayload{
			Url:  strPtr("https://www.instagram.com/p/WebsiteHandler/"),
			Text: &captionText,
		},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body=%s", resp.StatusCode, data)
	}
	var created api.Submission
	if err := json.Unmarshal(data, &created); err != nil {
		t.Fatal(err)
	}
	if created.Status != api.SubmissionStatusResolved || len(created.Extractions) != 1 || created.Extractions[0].EvidenceTypeUsed != api.EvidenceTypeWebsite {
		t.Errorf("submission = %+v", created)
	}
	if websiteFetcher.calls != 1 || websiteFetcher.last != "https://restaurant.example/menu" {
		t.Errorf("website fetch calls=%d last=%q", websiteFetcher.calls, websiteFetcher.last)
	}
}

func TestCreateSubmissionMultiFixtureReturnsArrays(t *testing.T) {
	ts, catalog := newTestServer(t, "")
	fx, ok := catalog.Get("multi-caption-address")
	if !ok {
		t.Fatal("multi-caption-address fixture missing")
	}
	resp, data := doJSONRequest(t, http.MethodPost, ts.URL+"/v1/submissions", api.CreateSubmissionRequest{
		Payload:    fx.Payload,
		Simulation: &api.SimulationInput{FixtureId: fx.Id},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body=%s", resp.StatusCode, data)
	}
	var created api.Submission
	if err := json.Unmarshal(data, &created); err != nil {
		t.Fatal(err)
	}
	if len(created.Extractions) != 2 || len(created.Pins) != 2 {
		t.Fatalf("extractions/pins = %d/%d, want 2/2", len(created.Extractions), len(created.Pins))
	}
	if created.Extractions[0].RestaurantName != "Joe's Pizza" || created.Extractions[1].RestaurantName != "Via Carota" {
		t.Errorf("extractions = %+v", created.Extractions)
	}
	if created.Pins[0].Label != "Joe's Pizza" || created.Pins[1].Label != "Via Carota" {
		t.Errorf("pins = %+v", created.Pins)
	}
	if created.Mode != api.SubmissionModeMock {
		t.Errorf("mode = %q, want mock", created.Mode)
	}
}
