package pipeline

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/api"
)

// ValidationError is a client-input error with a stable machine-readable code.
type ValidationError struct {
	Code    string
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}

func validationError(code, message string) *ValidationError {
	return &ValidationError{Code: code, Message: message}
}

// Result is the deterministic output of the local mock pipeline.
type Result struct {
	PayloadTypes    []api.PayloadType
	EvidenceProfile []api.EvidenceType
	Status          api.SubmissionStatus
	Stages          []api.PipelineStage
	Extraction      api.ExtractionResult
	Pin             api.MapPin
	Mock            bool
}

// PayloadTypes reports which payload content kinds are present, in stable order.
func PayloadTypes(payload api.SharePayload) []api.PayloadType {
	hasURL := payload.Url != nil && strings.TrimSpace(*payload.Url) != ""
	hasText := payload.Text != nil && strings.TrimSpace(*payload.Text) != ""
	hasImage := false
	hasAudio := false
	if payload.Media != nil {
		for _, ref := range *payload.Media {
			switch ref.Kind {
			case api.MediaKindImage:
				hasImage = true
			case api.MediaKindAudio:
				hasAudio = true
			}
		}
	}

	types := make([]api.PayloadType, 0, 4)
	if hasURL {
		types = append(types, api.PayloadTypeUrl)
	}
	if hasText {
		types = append(types, api.PayloadTypeText)
	}
	if hasImage {
		types = append(types, api.PayloadTypeImage)
	}
	if hasAudio {
		types = append(types, api.PayloadTypeAudio)
	}
	return types
}

// ValidateSubmission checks a simulator request payload against the selected fixture.
func ValidateSubmission(fx api.Fixture, payload api.SharePayload, simulation *api.SimulationInput) error {
	if simulation == nil || strings.TrimSpace(simulation.FixtureId) == "" {
		return validationError("missing_fixture", "simulation.fixtureId is required for the local mock pipeline")
	}

	if simulation.EvidenceProfile != nil {
		if len(*simulation.EvidenceProfile) == 0 {
			return validationError("invalid_evidence_profile", "evidence profile override must not be empty")
		}
		for _, ev := range *simulation.EvidenceProfile {
			if !ev.Valid() {
				return validationError("invalid_evidence_profile", fmt.Sprintf("unknown evidence type %q", ev))
			}
		}
	}

	if len(PayloadTypes(payload)) == 0 {
		return validationError("empty_payload", "payload must include a URL, non-empty text, or media")
	}

	if payload.Url != nil && strings.TrimSpace(*payload.Url) != "" {
		parsed, err := url.ParseRequestURI(strings.TrimSpace(*payload.Url))
		if err != nil || parsed.Scheme == "" {
			return validationError("invalid_payload", "payload.url must be an absolute URL")
		}
	}

	if payload.Media != nil {
		for _, ref := range *payload.Media {
			if strings.TrimSpace(ref.FixtureAssetId) == "" || !ref.Kind.Valid() {
				return validationError("invalid_payload", "media references need a valid kind and fixtureAssetId")
			}
			found := false
			for _, asset := range fx.Media {
				if asset.AssetId == ref.FixtureAssetId {
					if asset.Kind != ref.Kind {
						return validationError("invalid_payload", fmt.Sprintf("media asset %q kind does not match reference", ref.FixtureAssetId))
					}
					found = true
					break
				}
			}
			if !found {
				return validationError("invalid_payload", fmt.Sprintf("media asset %q is not part of fixture %q", ref.FixtureAssetId, fx.Id))
			}
		}
	}

	return nil
}

// Run executes the deterministic mock pipeline for a validated submission.
func Run(fx api.Fixture, payload api.SharePayload, evidenceOverride *[]api.EvidenceType) Result {
	payloadTypes := PayloadTypes(payload)
	profile := fx.EvidenceProfile
	if evidenceOverride != nil {
		profile = *evidenceOverride
	}

	extraction := fx.ExpectedExtraction
	pin := fx.ExpectedPin
	profileSummary := joinEvidence(profile)

	stages := []api.PipelineStage{
		{
			Name:    api.Capture,
			Status:  api.StageStatusSucceeded,
			Summary: "Captured payload types: " + joinPayloadTypes(payloadTypes),
		},
		{
			Name:    api.ClassifyEvidence,
			Status:  api.StageStatusSucceeded,
			Summary: "Mock evidence profile: " + profileSummary,
		},
		{
			Name:    api.ExtractCandidate,
			Status:  api.StageStatusSucceeded,
			Summary: fmt.Sprintf("Mock extraction from %s: %s", extraction.EvidenceTypeUsed, extraction.RestaurantName),
		},
		{
			Name:    api.ResolveRestaurant,
			Status:  api.StageStatusSucceeded,
			Summary: "Mock resolution: " + extraction.Address,
		},
		{
			Name:    api.Geocode,
			Status:  api.StageStatusSucceeded,
			Summary: fmt.Sprintf("Mock coordinates for %s: %.6f, %.6f", pin.Label, pin.Latitude, pin.Longitude),
		},
		{
			Name:    api.CreatePin,
			Status:  api.StageStatusSucceeded,
			Summary: "Mock pin created: " + pin.Label,
		},
	}

	return Result{
		PayloadTypes:    payloadTypes,
		EvidenceProfile: profile,
		Status:          api.SubmissionStatusResolved,
		Stages:          stages,
		Extraction:      extraction,
		Pin:             pin,
		Mock:            true,
	}
}

func joinPayloadTypes(types []api.PayloadType) string {
	if len(types) == 0 {
		return "none"
	}
	parts := make([]string, len(types))
	for i, t := range types {
		parts[i] = string(t)
	}
	return strings.Join(parts, ", ")
}

func joinEvidence(types []api.EvidenceType) string {
	if len(types) == 0 {
		return "none"
	}
	parts := make([]string, len(types))
	for i, t := range types {
		parts[i] = string(t)
	}
	return strings.Join(parts, ", ")
}
