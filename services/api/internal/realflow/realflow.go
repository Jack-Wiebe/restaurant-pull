// Package realflow orchestrates the Real Share pipeline: caption fetch,
// deterministic caption-address extraction, and Nominatim geocoding.
package realflow

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/api"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/caption"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/geocode"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/instagram"
)

// Fetcher retrieves a caption for a public Instagram post/reel URL.
type Fetcher interface {
	FetchCaption(ctx context.Context, rawURL string) (string, error)
}

// Geocoder converts an address into coordinates.
type Geocoder interface {
	Geocode(ctx context.Context, address string) (geocode.Location, error)
}

// ValidationError is a client input error with a stable code.
type ValidationError struct {
	Code    string
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

// FetchError indicates live caption retrieval failed; the caller may retry
// with a manually provided caption.
type FetchError struct {
	Message string
	Err     error
}

func (e *FetchError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %v", e.Message, e.Err)
	}
	return e.Message
}

func (e *FetchError) Unwrap() error { return e.Err }

// Input is the raw real-share payload submitted by the client.
type Input struct {
	Payload api.SharePayload
}

// Output is the persisted shape of a real-share pipeline run.
type Output struct {
	Payload         api.SharePayload
	EvidenceProfile []api.EvidenceType
	Status          api.SubmissionStatus
	Stages          []api.PipelineStage
	Extraction      *api.ExtractionResult
	Pin             *api.MapPin
	Mode            api.SubmissionMode
}

// Run executes the real-share pipeline. Validation and fetch failures are
// returned as errors; extraction/geocoding failures are represented in the
// returned Output with status failed so the caller can persist a trace.
func Run(ctx context.Context, input Input, fetcher Fetcher, geocoder Geocoder) (Output, error) {
	payload := input.Payload
	if payload.Url == nil || strings.TrimSpace(*payload.Url) == "" {
		return Output{}, &ValidationError{Code: "invalid_payload", Message: "Real Share requires an Instagram post or reel URL"}
	}
	if payload.Media != nil && len(*payload.Media) > 0 {
		return Output{}, &ValidationError{Code: "invalid_payload", Message: "media payloads are not supported in Real Share mode yet"}
	}

	parsed, err := instagram.ParseURL(*payload.Url)
	if err != nil {
		if errors.Is(err, instagram.ErrUnsupportedURL) {
			return Output{}, &ValidationError{Code: "unsupported_url", Message: err.Error()}
		}
		return Output{}, &ValidationError{Code: "invalid_payload", Message: err.Error()}
	}

	manualCaption := payload.Text != nil && strings.TrimSpace(*payload.Text) != ""
	captionText := ""
	if manualCaption {
		captionText = strings.TrimSpace(*payload.Text)
	} else {
		if fetcher == nil {
			return Output{}, &FetchError{Message: "caption fetcher is not configured; paste the caption manually and retry"}
		}
		fetched, err := fetcher.FetchCaption(ctx, parsed.CanonicalURL)
		if err != nil {
			return Output{}, &FetchError{
				Message: "could not fetch caption from Instagram; paste the caption manually and try again",
				Err:     err,
			}
		}
		captionText = strings.TrimSpace(fetched)
		if captionText == "" {
			return Output{}, &FetchError{Message: "Instagram returned an empty caption; paste the caption manually and try again"}
		}
	}

	canonicalURL := parsed.CanonicalURL
	resolvedPayload := api.SharePayload{Url: &canonicalURL, Text: &captionText}

	stages := []api.PipelineStage{{
		Name:    api.Capture,
		Status:  api.StageStatusSucceeded,
		Source:  api.ProvenanceReal,
		Summary: "Captured real share URL: " + canonicalURL,
	}}
	if manualCaption {
		stages = append(stages, api.PipelineStage{
			Name:    api.FetchCaption,
			Status:  api.StageStatusSkipped,
			Source:  api.ProvenanceReal,
			Summary: "Using manually provided caption; live fetch skipped",
		})
	} else {
		stages = append(stages, api.PipelineStage{
			Name:    api.FetchCaption,
			Status:  api.StageStatusSucceeded,
			Source:  api.ProvenanceReal,
			Summary: fmt.Sprintf("Fetched caption from Instagram embed (%d characters)", len([]rune(captionText))),
		})
	}

	evidenceProfile := []api.EvidenceType{api.EvidenceTypeCaption}
	stages = append(stages, api.PipelineStage{
		Name:    api.ClassifyEvidence,
		Status:  api.StageStatusSucceeded,
		Source:  api.ProvenanceReal,
		Summary: "Real evidence profile: caption",
	})

	extracted, err := caption.Extract(captionText)
	if err != nil {
		stages = append(stages, api.PipelineStage{
			Name:    api.ExtractCandidate,
			Status:  api.StageStatusFailed,
			Source:  api.ProvenanceReal,
			Summary: "Caption-address extraction failed: " + err.Error(),
		})
		for _, skipped := range []struct {
			name    api.StageName
			summary string
		}{
			{api.ResolveRestaurant, "Skipped because caption extraction failed"},
			{api.Geocode, "Skipped because caption extraction failed"},
			{api.CreatePin, "Skipped because caption extraction failed"},
		} {
			stages = append(stages, api.PipelineStage{
				Name:    skipped.name,
				Status:  api.StageStatusSkipped,
				Source:  api.ProvenanceReal,
				Summary: skipped.summary,
			})
		}
		return Output{
			Payload:         resolvedPayload,
			EvidenceProfile: evidenceProfile,
			Status:          api.SubmissionStatusFailed,
			Stages:          stages,
			Mode:            api.SubmissionModeReal,
		}, nil
	}

	stages = append(stages, api.PipelineStage{
		Name:    api.ExtractCandidate,
		Status:  api.StageStatusSucceeded,
		Source:  api.ProvenanceReal,
		Summary: fmt.Sprintf("Real caption-address extraction: %s — %s", extracted.RestaurantName, extracted.Address),
	})
	extraction := &api.ExtractionResult{
		RestaurantName:   extracted.RestaurantName,
		Address:          extracted.Address,
		EvidenceTypeUsed: api.EvidenceTypeCaption,
		Source:           api.ProvenanceReal,
	}
	stages = append(stages, api.PipelineStage{
		Name:    api.ResolveRestaurant,
		Status:  api.StageStatusSucceeded,
		Source:  api.ProvenanceReal,
		Summary: fmt.Sprintf("Resolved restaurant candidate from caption rules: %s — %s", extracted.RestaurantName, extracted.Address),
	})

	if geocoder == nil {
		stages = append(stages,
			api.PipelineStage{
				Name:    api.Geocode,
				Status:  api.StageStatusFailed,
				Source:  api.ProvenanceReal,
				Summary: "Geocoding failed: geocoder is not configured",
			},
			api.PipelineStage{
				Name:    api.CreatePin,
				Status:  api.StageStatusSkipped,
				Source:  api.ProvenanceReal,
				Summary: "Skipped because geocoding failed",
			},
		)
		return Output{
			Payload:         resolvedPayload,
			EvidenceProfile: evidenceProfile,
			Status:          api.SubmissionStatusFailed,
			Stages:          stages,
			Extraction:      extraction,
			Mode:            api.SubmissionModeReal,
		}, nil
	}

	location, err := geocoder.Geocode(ctx, extracted.Address)
	if err != nil {
		stages = append(stages,
			api.PipelineStage{
				Name:    api.Geocode,
				Status:  api.StageStatusFailed,
				Source:  api.ProvenanceReal,
				Summary: "Geocoding failed: " + err.Error(),
			},
			api.PipelineStage{
				Name:    api.CreatePin,
				Status:  api.StageStatusSkipped,
				Source:  api.ProvenanceReal,
				Summary: "Skipped because geocoding failed",
			},
		)
		return Output{
			Payload:         resolvedPayload,
			EvidenceProfile: evidenceProfile,
			Status:          api.SubmissionStatusFailed,
			Stages:          stages,
			Extraction:      extraction,
			Mode:            api.SubmissionModeReal,
		}, nil
	}

	stages = append(stages,
		api.PipelineStage{
			Name:    api.Geocode,
			Status:  api.StageStatusSucceeded,
			Source:  api.ProvenanceReal,
			Summary: fmt.Sprintf("Geocoded via OpenStreetMap: %.6f, %.6f", location.Latitude, location.Longitude),
		},
		api.PipelineStage{
			Name:    api.CreatePin,
			Status:  api.StageStatusSucceeded,
			Source:  api.ProvenanceReal,
			Summary: "Pin created: " + extracted.RestaurantName,
		},
	)
	pin := &api.MapPin{
		Label:     extracted.RestaurantName,
		Address:   extracted.Address,
		Latitude:  location.Latitude,
		Longitude: location.Longitude,
	}
	return Output{
		Payload:         resolvedPayload,
		EvidenceProfile: evidenceProfile,
		Status:          api.SubmissionStatusResolved,
		Stages:          stages,
		Extraction:      extraction,
		Pin:             pin,
		Mode:            api.SubmissionModeReal,
	}, nil
}
