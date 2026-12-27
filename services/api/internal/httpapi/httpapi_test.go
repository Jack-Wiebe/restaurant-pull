package httpapi

import (
	"bytes"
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
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/store"
)

const repoFixturesDir = "../../../../fixtures"

func newTestServer(t *testing.T, storePath string) (*httptest.Server, *fixtures.Catalog) {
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
	server := New(catalog, st)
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
	if len(list.Fixtures) != 5 {
		t.Fatalf("fixtures len = %d, want 5", len(list.Fixtures))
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
	if created.Status != api.SubmissionStatusResolved || !created.Mock {
		t.Errorf("status/mock = %q/%v, want resolved/true", created.Status, created.Mock)
	}
	if created.Extraction == nil || *created.Extraction != fx.ExpectedExtraction {
		t.Errorf("extraction = %+v, want %+v", created.Extraction, fx.ExpectedExtraction)
	}
	if created.Pin == nil || *created.Pin != fx.ExpectedPin {
		t.Errorf("pin = %+v, want %+v", created.Pin, fx.ExpectedPin)
	}
	if len(created.Stages) != 6 {
		t.Errorf("stages len = %d, want 6", len(created.Stages))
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
			name:     "missing simulation",
			body:     api.CreateSubmissionRequest{Payload: api.SharePayload{Text: strPtr("hello")}},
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
