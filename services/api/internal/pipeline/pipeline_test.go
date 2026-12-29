package pipeline

import (
	"errors"
	"reflect"
	"testing"

	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/api"
)

func strPtr(v string) *string { return &v }

func TestPayloadTypesDetectsContent(t *testing.T) {
	media := []api.MediaRef{
		{Kind: api.MediaKindImage, FixtureAssetId: "a.png"},
		{Kind: api.MediaKindAudio, FixtureAssetId: "b.wav"},
	}
	got := PayloadTypes(api.SharePayload{
		Url:   strPtr("https://example.com/p/1"),
		Text:  strPtr("  caption  "),
		Media: &media,
	})
	want := []api.PayloadType{
		api.PayloadTypeUrl,
		api.PayloadTypeText,
		api.PayloadTypeImage,
		api.PayloadTypeAudio,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("PayloadTypes() = %v, want %v", got, want)
	}

	got = PayloadTypes(api.SharePayload{Text: strPtr("   ")})
	if len(got) != 0 {
		t.Errorf("PayloadTypes(blank text) = %v, want empty", got)
	}
}

func TestRunProducesMockStagesAndExpectedResult(t *testing.T) {
	fx := api.Fixture{
		Id:    "caption-address",
		Title: "Address in caption",
		Payload: api.SharePayload{
			Url:  strPtr("https://www.instagram.com/p/demo/"),
			Text: strPtr("Lunch at Joe's Pizza, 7 Carmine St, New York, NY 10014"),
		},
		PayloadTypes:    []api.PayloadType{api.PayloadTypeUrl, api.PayloadTypeText},
		EvidenceProfile: []api.EvidenceType{api.EvidenceTypeCaption},
		ExpectedExtractions: []api.ExtractionResult{{
			RestaurantName:   "Joe's Pizza",
			Address:          "7 Carmine St, New York, NY 10014",
			EvidenceTypeUsed: api.EvidenceTypeCaption,
			Source:           api.ProvenanceMock,
		}},
		ExpectedPins: []api.MapPin{{
			Label:     "Joe's Pizza",
			Address:   "7 Carmine St, New York, NY 10014",
			Latitude:  40.730556,
			Longitude: -74.00249,
		}},
	}

	result := Run(fx, fx.Payload, nil)

	if result.Status != api.SubmissionStatusResolved {
		t.Errorf("status = %q, want resolved", result.Status)
	}
	if result.Mode != api.SubmissionModeMock {
		t.Errorf("Mode = %q, want mock", result.Mode)
	}
	if !reflect.DeepEqual(result.Extractions, fx.ExpectedExtractions) {
		t.Errorf("Extractions = %+v, want %+v", result.Extractions, fx.ExpectedExtractions)
	}
	if !reflect.DeepEqual(result.Pins, fx.ExpectedPins) {
		t.Errorf("Pins = %+v, want %+v", result.Pins, fx.ExpectedPins)
	}
	if !reflect.DeepEqual(result.PayloadTypes, fx.PayloadTypes) {
		t.Errorf("PayloadTypes = %v, want %v", result.PayloadTypes, fx.PayloadTypes)
	}
	if !reflect.DeepEqual(result.EvidenceProfile, fx.EvidenceProfile) {
		t.Errorf("EvidenceProfile = %v, want %v", result.EvidenceProfile, fx.EvidenceProfile)
	}

	wantStages := []api.StageName{
		api.Capture,
		api.ClassifyEvidence,
		api.ExtractCandidate,
		api.ResolveRestaurant,
		api.Geocode,
		api.CreatePin,
	}
	if len(result.Stages) != len(wantStages) {
		t.Fatalf("stage count = %d, want %d", len(result.Stages), len(wantStages))
	}
	for i, stage := range result.Stages {
		if stage.Name != wantStages[i] {
			t.Errorf("stage[%d].Name = %q, want %q", i, stage.Name, wantStages[i])
		}
		if stage.Status != api.StageStatusSucceeded {
			t.Errorf("stage[%d] %q status = %q, want succeeded", i, stage.Name, stage.Status)
		}
		if stage.Source != api.ProvenanceMock {
			t.Errorf("stage[%d] %q source = %q, want mock", i, stage.Name, stage.Source)
		}
		if stage.Summary == "" {
			t.Errorf("stage[%d] %q has empty summary", i, stage.Name)
		}
	}
}

func TestRunSupportsMultipleMockResults(t *testing.T) {
	fx := api.Fixture{
		Id:              "multi",
		Payload:         api.SharePayload{Text: strPtr("Two addresses")},
		PayloadTypes:    []api.PayloadType{api.PayloadTypeText},
		EvidenceProfile: []api.EvidenceType{api.EvidenceTypeCaption},
		ExpectedExtractions: []api.ExtractionResult{
			{RestaurantName: "A", Address: "1 A St", EvidenceTypeUsed: api.EvidenceTypeCaption, Source: api.ProvenanceMock},
			{RestaurantName: "B", Address: "2 B St", EvidenceTypeUsed: api.EvidenceTypeCaption, Source: api.ProvenanceMock},
		},
		ExpectedPins: []api.MapPin{
			{Label: "A", Address: "1 A St", Latitude: 40, Longitude: -74},
			{Label: "B", Address: "2 B St", Latitude: 41, Longitude: -75},
		},
	}
	result := Run(fx, fx.Payload, nil)
	if len(result.Extractions) != 2 || len(result.Pins) != 2 {
		t.Fatalf("results = %+v / %+v, want 2 each", result.Extractions, result.Pins)
	}
}

func TestRunUsesEvidenceProfileOverride(t *testing.T) {
	fx := api.Fixture{
		Id:              "linked-profile",
		Payload:         api.SharePayload{Url: strPtr("https://www.instagram.com/p/demo/")},
		PayloadTypes:    []api.PayloadType{api.PayloadTypeUrl},
		EvidenceProfile: []api.EvidenceType{api.EvidenceTypeLinkedProfile},
		ExpectedExtractions: []api.ExtractionResult{{
			RestaurantName:   "Via Carota",
			Address:          "51 Grove St",
			EvidenceTypeUsed: api.EvidenceTypeLinkedProfile,
			Source:           api.ProvenanceMock,
		}},
		ExpectedPins: []api.MapPin{{Label: "Via Carota", Address: "51 Grove St", Latitude: 40.73, Longitude: -74.0}},
	}
	override := []api.EvidenceType{api.EvidenceTypeCaption, api.EvidenceTypeLinkedProfile}

	result := Run(fx, fx.Payload, &override)
	if !reflect.DeepEqual(result.EvidenceProfile, override) {
		t.Errorf("EvidenceProfile = %v, want %v", result.EvidenceProfile, override)
	}
}

func TestValidateSubmissionPayload(t *testing.T) {
	media := []api.MediaRef{{Kind: api.MediaKindImage, FixtureAssetId: "storefront.png"}}
	assetLabel := "Fixture image"
	fx := api.Fixture{
		Id: "image-only",
		Payload: api.SharePayload{
			Url:   strPtr("https://www.instagram.com/p/demo/"),
			Media: &media,
		},
		Media: []api.FixtureMedia{{
			AssetId: "storefront.png",
			Kind:    api.MediaKindImage,
			Url:     "/v1/fixtures/image-only/media/storefront.png",
			Label:   assetLabel,
		}},
	}

	tests := []struct {
		name       string
		payload    api.SharePayload
		simulation *api.SimulationInput
		wantCode   string
		wantErr    bool
	}{
		{
			name:       "valid",
			payload:    api.SharePayload{Url: strPtr("https://www.instagram.com/p/demo/"), Text: strPtr("caption")},
			simulation: &api.SimulationInput{FixtureId: "image-only"},
		},
		{
			name:       "missing simulation",
			payload:    api.SharePayload{Url: strPtr("https://www.instagram.com/p/demo/")},
			simulation: nil,
			wantErr:    true,
			wantCode:   "missing_fixture",
		},
		{
			name:       "empty fixture id",
			payload:    api.SharePayload{Url: strPtr("https://www.instagram.com/p/demo/")},
			simulation: &api.SimulationInput{FixtureId: "  "},
			wantErr:    true,
			wantCode:   "missing_fixture",
		},
		{
			name:       "empty payload",
			payload:    api.SharePayload{},
			simulation: &api.SimulationInput{FixtureId: "image-only"},
			wantErr:    true,
			wantCode:   "empty_payload",
		},
		{
			name:       "blank text only",
			payload:    api.SharePayload{Text: strPtr("   ")},
			simulation: &api.SimulationInput{FixtureId: "image-only"},
			wantErr:    true,
			wantCode:   "empty_payload",
		},
		{
			name:       "malformed url",
			payload:    api.SharePayload{Url: strPtr("not a url")},
			simulation: &api.SimulationInput{FixtureId: "image-only"},
			wantErr:    true,
			wantCode:   "invalid_payload",
		},
		{
			name: "unknown media asset",
			payload: api.SharePayload{Media: &[]api.MediaRef{{
				Kind:           api.MediaKindImage,
				FixtureAssetId: "missing.png",
			}}},
			simulation: &api.SimulationInput{FixtureId: "image-only"},
			wantErr:    true,
			wantCode:   "invalid_payload",
		},
		{
			name: "media kind mismatch",
			payload: api.SharePayload{Media: &[]api.MediaRef{{
				Kind:           api.MediaKindAudio,
				FixtureAssetId: "storefront.png",
			}}},
			simulation: &api.SimulationInput{FixtureId: "image-only"},
			wantErr:    true,
			wantCode:   "invalid_payload",
		},
		{
			name:       "unknown evidence profile",
			payload:    api.SharePayload{Url: strPtr("https://www.instagram.com/p/demo/")},
			simulation: &api.SimulationInput{FixtureId: "image-only", EvidenceProfile: &[]api.EvidenceType{"telepathy"}},
			wantErr:    true,
			wantCode:   "invalid_evidence_profile",
		},
		{
			name:       "empty evidence profile override",
			payload:    api.SharePayload{Url: strPtr("https://www.instagram.com/p/demo/")},
			simulation: &api.SimulationInput{FixtureId: "image-only", EvidenceProfile: &[]api.EvidenceType{}},
			wantErr:    true,
			wantCode:   "invalid_evidence_profile",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateSubmission(fx, tt.payload, tt.simulation)
			if !tt.wantErr {
				if err != nil {
					t.Fatalf("ValidateSubmission() error = %v, want nil", err)
				}
				return
			}
			if err == nil {
				t.Fatal("ValidateSubmission() error = nil, want error")
			}
			var validationErr *ValidationError
			if !errors.As(err, &validationErr) {
				t.Fatalf("error type = %T, want *ValidationError", err)
			}
			if validationErr.Code != tt.wantCode {
				t.Errorf("code = %q, want %q", validationErr.Code, tt.wantCode)
			}
		})
	}
}
