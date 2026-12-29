package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/api"
	"github.com/google/uuid"
)

func testSubmission(t *testing.T, label string, createdAt time.Time) api.Submission {
	t.Helper()
	text := label
	return api.Submission{
		Id:              uuid.New(),
		CreatedAt:       createdAt,
		Payload:         api.SharePayload{Text: &text},
		PayloadTypes:    []api.PayloadType{api.PayloadTypeText},
		EvidenceProfile: []api.EvidenceType{api.EvidenceTypeCaption},
		Status:          api.SubmissionStatusResolved,
		Stages:          []api.PipelineStage{},
		Mode:            api.SubmissionModeMock,
	}
}

func TestStorePersistsAcrossReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "submissions.json")
	s, err := New(path)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if got := s.List(); len(got) != 0 {
		t.Fatalf("initial List() len = %d, want 0", len(got))
	}

	older := testSubmission(t, "older", time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC))
	newer := testSubmission(t, "newer", time.Date(2026, 12, 27, 11, 0, 0, 0, time.UTC))
	if err := s.Create(older); err != nil {
		t.Fatalf("Create(older) error = %v", err)
	}
	if err := s.Create(newer); err != nil {
		t.Fatalf("Create(newer) error = %v", err)
	}

	list := s.List()
	if len(list) != 2 {
		t.Fatalf("List() len = %d, want 2", len(list))
	}
	if list[0].Id != newer.Id || list[1].Id != older.Id {
		t.Errorf("List() is not newest first: got %s then %s", list[0].Id, list[1].Id)
	}

	reopened, err := New(path)
	if err != nil {
		t.Fatalf("New(reopen) error = %v", err)
	}
	reopenedList := reopened.List()
	if len(reopenedList) != 2 {
		t.Fatalf("reopened List() len = %d, want 2", len(reopenedList))
	}
	if reopenedList[0].Id != newer.Id || reopenedList[1].Id != older.Id {
		t.Errorf("reopened List() order mismatch")
	}

	got, ok := reopened.Get(newer.Id)
	if !ok {
		t.Fatalf("Get(%s) not found", newer.Id)
	}
	if got.Payload.Text == nil || *got.Payload.Text != "newer" {
		t.Errorf("Get() payload text = %v, want newer", got.Payload.Text)
	}
	if _, ok := reopened.Get(uuid.New()); ok {
		t.Error("Get(random id) returned ok")
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read persisted file: %v", err)
	}
	if len(data) == 0 {
		t.Error("persisted file is empty")
	}
}

func TestStoreListReturnsCopy(t *testing.T) {
	s, err := New(filepath.Join(t.TempDir(), "submissions.json"))
	if err != nil {
		t.Fatal(err)
	}
	sub := testSubmission(t, "one", time.Now().UTC())
	if err := s.Create(sub); err != nil {
		t.Fatal(err)
	}
	list := s.List()
	list[0].Mode = api.SubmissionModeReal
	if s.List()[0].Mode != api.SubmissionModeMock {
		t.Error("mutating List() result mutated store state")
	}
}

func TestStoreClearRemovesAllSubmissionsAndPersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "submissions.json")
	s, err := New(path)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if err := s.Create(testSubmission(t, "one", time.Now().UTC())); err != nil {
		t.Fatal(err)
	}
	if err := s.Create(testSubmission(t, "two", time.Now().UTC())); err != nil {
		t.Fatal(err)
	}
	if err := s.Clear(); err != nil {
		t.Fatalf("Clear() error = %v", err)
	}
	if got := len(s.List()); got != 0 {
		t.Errorf("List() len after Clear = %d, want 0", got)
	}
	reopened, err := New(path)
	if err != nil {
		t.Fatalf("New(reopen) error = %v", err)
	}
	if got := len(reopened.List()); got != 0 {
		t.Errorf("reopened List() len after Clear = %d, want 0", got)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read cleared file: %v", err)
	}
	if strings.TrimSpace(string(data)) != "{\n  \"submissions\": []\n}" {
		t.Errorf("cleared file = %q, want empty submissions list", data)
	}
}

func TestStoreRejectsCorruptFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "submissions.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := New(path); err == nil {
		t.Fatal("New(corrupt) error = nil, want error")
	}
}

func TestStoreRejectsDuplicateID(t *testing.T) {
	s, err := New(filepath.Join(t.TempDir(), "submissions.json"))
	if err != nil {
		t.Fatal(err)
	}
	sub := testSubmission(t, "one", time.Now().UTC())
	if err := s.Create(sub); err != nil {
		t.Fatal(err)
	}
	if err := s.Create(sub); err == nil {
		t.Fatal("Create(duplicate) error = nil, want error")
	}
}

func TestStoreConcurrentCreates(t *testing.T) {
	s, err := New(filepath.Join(t.TempDir(), "submissions.json"))
	if err != nil {
		t.Fatal(err)
	}
	const n = 20
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		go func(i int) {
			sub := testSubmission(t, "concurrent", time.Now().UTC().Add(time.Duration(i)*time.Millisecond))
			errs <- s.Create(sub)
		}(i)
	}
	for i := 0; i < n; i++ {
		if err := <-errs; err != nil {
			t.Errorf("concurrent Create error = %v", err)
		}
	}
	if got := len(s.List()); got != n {
		t.Errorf("List() len = %d, want %d", got, n)
	}
}

func TestStoreMigratesLegacySingularSubmission(t *testing.T) {
	path := filepath.Join(t.TempDir(), "submissions.json")
	legacy := `{
  "submissions": [
    {
      "id": "11111111-1111-4111-8111-111111111111",
      "createdAt": "2026-12-27T12:00:00Z",
      "payload": {"url": "https://www.instagram.com/p/legacy/", "text": "Lunch at Joe's Pizza, 7 Carmine St, New York, NY 10014"},
      "payloadTypes": ["url", "text"],
      "evidenceProfile": ["caption"],
      "status": "resolved",
      "mode": "real",
      "stages": [],
      "extraction": {
        "restaurantName": "Joe's Pizza",
        "address": "7 Carmine St, New York, NY 10014",
        "evidenceTypeUsed": "caption",
        "source": "real"
      },
      "pin": {
        "label": "Joe's Pizza",
        "address": "7 Carmine St, New York, NY 10014",
        "latitude": 40.730556,
        "longitude": -74.00249
      }
    }
  ]
}`
	if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := New(path)
	if err != nil {
		t.Fatalf("New(legacy) error = %v", err)
	}
	list := s.List()
	if len(list) != 1 {
		t.Fatalf("List() len = %d, want 1", len(list))
	}
	if len(list[0].Extractions) != 1 || list[0].Extractions[0].RestaurantName != "Joe's Pizza" {
		t.Errorf("Extractions = %+v, want migrated singular extraction", list[0].Extractions)
	}
	if len(list[0].Pins) != 1 || list[0].Pins[0].Label != "Joe's Pizza" {
		t.Errorf("Pins = %+v, want migrated singular pin", list[0].Pins)
	}
}
