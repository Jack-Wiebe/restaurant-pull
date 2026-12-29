package fixtures

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/api"
)

const repoFixturesDir = "../../../../fixtures"

func TestLoadBundlesAllEvidenceScenarios(t *testing.T) {
	catalog, err := Load(repoFixturesDir)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	list := catalog.List()
	if len(list) != 6 {
		t.Fatalf("fixture count = %d, want 6", len(list))
	}

	wantIDs := []string{
		"audio-only",
		"caption-address",
		"image-only",
		"linked-profile",
		"multi-caption-address",
		"website-address",
	}
	for i, want := range wantIDs {
		if list[i].Id != want {
			t.Errorf("fixture[%d].Id = %q, want %q", i, list[i].Id, want)
		}
	}

	seenEvidence := map[api.EvidenceType]bool{}
	for _, fx := range list {
		for _, ev := range fx.EvidenceProfile {
			seenEvidence[ev] = true
		}
		if len(fx.ExpectedExtractions) == 0 || len(fx.ExpectedPins) != len(fx.ExpectedExtractions) {
			t.Errorf("fixture %q has mismatched expected arrays", fx.Id)
		}
		for i, extraction := range fx.ExpectedExtractions {
			if extraction.RestaurantName == "" || extraction.Address == "" {
				t.Errorf("fixture %q extraction[%d] incomplete", fx.Id, i)
			}
			if fx.ExpectedPins[i].Label != extraction.RestaurantName {
				t.Errorf("fixture %q pin[%d] label %q != restaurant %q", fx.Id, i, fx.ExpectedPins[i].Label, extraction.RestaurantName)
			}
		}
	}

	for _, want := range []api.EvidenceType{
		api.EvidenceTypeCaption,
		api.EvidenceTypeLinkedProfile,
		api.EvidenceTypeWebsite,
		api.EvidenceTypeImage,
		api.EvidenceTypeAudio,
	} {
		if !seenEvidence[want] {
			t.Errorf("no fixture covers evidence type %q", want)
		}
	}
}

func TestMediaPathResolvesFixtureAssets(t *testing.T) {
	catalog, err := Load(repoFixturesDir)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	path, ok := catalog.MediaPath("image-only", "storefront.png")
	if !ok {
		t.Fatal("MediaPath(image-only, storefront.png) not found")
	}
	if !strings.HasSuffix(path, filepath.Join("fixtures", "assets", "image-only", "storefront.png")) {
		t.Errorf("unexpected media path %q", path)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("media file missing: %v", err)
	}

	if _, ok := catalog.MediaPath("image-only", "missing.png"); ok {
		t.Error("MediaPath returned ok for missing asset")
	}
	if _, ok := catalog.MediaPath("unknown", "storefront.png"); ok {
		t.Error("MediaPath returned ok for unknown fixture")
	}
}

func TestLoadRejectsInvalidFixtures(t *testing.T) {
	validFixture := func(t *testing.T) api.Fixture {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(repoFixturesDir, "scenarios", "caption-address.json"))
		if err != nil {
			t.Fatal(err)
		}
		var fx api.Fixture
		if err := json.Unmarshal(data, &fx); err != nil {
			t.Fatal(err)
		}
		return fx
	}

	tests := []struct {
		name   string
		mutate func(t *testing.T, fx *api.Fixture, dir string)
		want   string
	}{
		{
			name: "payload types mismatch",
			mutate: func(t *testing.T, fx *api.Fixture, dir string) {
				fx.PayloadTypes = []api.PayloadType{api.PayloadTypeText}
			},
			want: "payloadTypes",
		},
		{
			name: "unknown evidence type",
			mutate: func(t *testing.T, fx *api.Fixture, dir string) {
				fx.EvidenceProfile = []api.EvidenceType{"telepathy"}
			},
			want: "evidence type",
		},
		{
			name: "missing asset file",
			mutate: func(t *testing.T, fx *api.Fixture, dir string) {
				fx.Media = []api.FixtureMedia{{
					AssetId: "missing.png",
					Kind:    api.MediaKindImage,
					Url:     "/v1/fixtures/caption-address/media/missing.png",
					Label:   "Missing",
				}}
				fx.Payload.Media = &[]api.MediaRef{{
					Kind:           api.MediaKindImage,
					FixtureAssetId: "missing.png",
				}}
				fx.PayloadTypes = []api.PayloadType{api.PayloadTypeUrl, api.PayloadTypeText, api.PayloadTypeImage}
			},
			want: "asset",
		},
		{
			name: "empty restaurant name",
			mutate: func(t *testing.T, fx *api.Fixture, dir string) {
				fx.ExpectedExtractions[0].RestaurantName = ""
			},
			want: "expectedExtractions",
		},
		{
			name: "non-mock expected extraction source",
			mutate: func(t *testing.T, fx *api.Fixture, dir string) {
				fx.ExpectedExtractions[0].Source = api.ProvenanceReal
			},
			want: "source",
		},
		{
			name: "mismatched expected pins count",
			mutate: func(t *testing.T, fx *api.Fixture, dir string) {
				fx.ExpectedPins = fx.ExpectedPins[:0]
			},
			want: "expectedPins",
		},
		{
			name: "file id mismatch",
			mutate: func(t *testing.T, fx *api.Fixture, dir string) {
				fx.Id = "different-id"
			},
			want: "id",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.MkdirAll(filepath.Join(dir, "scenarios"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o755); err != nil {
				t.Fatal(err)
			}
			fx := validFixture(t)
			tt.mutate(t, &fx, dir)

			data, err := json.Marshal(fx)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "scenarios", "caption-address.json"), data, 0o644); err != nil {
				t.Fatal(err)
			}

			_, err = Load(dir)
			if err == nil {
				t.Fatal("Load() error = nil, want error")
			}
			if !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(tt.want)) {
				t.Errorf("Load() error = %q, want it to contain %q", err.Error(), tt.want)
			}
		})
	}
}
