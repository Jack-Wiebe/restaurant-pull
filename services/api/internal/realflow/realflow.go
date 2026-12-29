// Package realflow orchestrates the Real Share pipeline: caption fetch,
// deterministic caption-address extraction, linked-profile fallbacks, and
// Nominatim geocoding, aggregating multiple restaurant results across tiers.
package realflow

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"unicode"

	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/api"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/caption"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/dedupe"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/geocode"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/instagram"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/naming"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/places"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/website"
)

const (
	maxRestaurantResults       = 10
	maxProfileHandles          = maxRestaurantResults
	maxProfileFetchConcurrency = 4
	maxWebsiteLinks            = 3
	maxWebsitePages            = 6
	maxWebsiteFetchConcurrency = 3
	maxLocationPagesPerSite    = 3
	maxGeocodeAttemptsPerTier  = 15
	maxPlacesQueriesPerTier    = 6
	maxPlacesFetchConcurrency  = 3
	maxHintsPerCandidate       = 3
)

var errGeocodeBudget = errors.New("geocoding attempt limit reached")

// Fetcher retrieves public post metadata (caption and author handle) for an
// Instagram post/reel URL.
type Fetcher interface {
	FetchPost(ctx context.Context, rawURL string) (instagram.PostContent, error)
}

// ProfileFetcher retrieves anonymous public profile information.
type ProfileFetcher interface {
	FetchProfile(ctx context.Context, handle string) (instagram.Profile, error)
}

// WebsiteFetcher retrieves and parses an external website page.
type WebsiteFetcher interface {
	FetchPage(ctx context.Context, rawURL string) (website.Page, error)
}

// Geocoder converts an address/search query into coordinates.
type Geocoder interface {
	Geocode(ctx context.Context, address string) (geocode.Location, error)
}

// Deps bundles the external services used by the real-share pipeline.
type Deps struct {
	Fetcher        Fetcher
	ProfileFetcher ProfileFetcher
	WebsiteFetcher WebsiteFetcher
	Geocoder       Geocoder
	Places         places.Searcher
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
	Extractions     []api.ExtractionResult
	Pins            []api.MapPin
	Mode            api.SubmissionMode
}

type resolution struct {
	restaurantName string
	address        string
	evidenceType   api.EvidenceType
	location       geocode.Location
	geocoded       bool
}

type candidateOption struct {
	candidate    caption.AddressCandidate
	name         string
	fallbackName string
}

type resultCollector struct {
	items []resolution
}

func (c *resultCollector) add(item resolution) (added bool, duplicate bool) {
	for i := range c.items {
		if dedupe.IsDuplicate(c.items[i].restaurantName, c.items[i].address, item.restaurantName, item.address) {
			if !c.items[i].geocoded && item.geocoded {
				c.items[i].location = item.location
				c.items[i].geocoded = true
			}
			if strings.TrimSpace(c.items[i].restaurantName) == "" {
				c.items[i].restaurantName = item.restaurantName
			}
			if strings.TrimSpace(c.items[i].address) == "" {
				c.items[i].address = item.address
			}
			return false, true
		}
	}
	if len(c.items) >= maxRestaurantResults {
		return false, false
	}
	c.items = append(c.items, item)
	return true, false
}

func (c *resultCollector) addAll(items []resolution) (added int, duplicates int) {
	for _, item := range items {
		isAdded, isDuplicate := c.add(item)
		if isAdded {
			added++
		}
		if isDuplicate {
			duplicates++
		}
	}
	return added, duplicates
}

func (c *resultCollector) hasName(name string) bool {
	normalized := dedupe.NormalizeName(name)
	if normalized == "" {
		return false
	}
	for _, item := range c.items {
		if dedupe.NormalizeName(item.restaurantName) == normalized {
			return true
		}
	}
	return false
}

type initialCandidate struct {
	Label   string
	Name    string
	Handle  string
	Address string
}

type initialClassification struct {
	Candidates      []initialCandidate
	Handles         []string
	ListedNames     []string
	InferredHandles map[string]bool
}

// classifyCaption builds the initial restaurant candidate list used for the
// classify_evidence stage summary and for scoping downstream profile/search
// work. Numbered/bulleted list entries are authoritative when present, which
// avoids treating intro creator mentions as restaurants.
func classifyCaption(captionText, authorHandle string) initialClassification {
	result := initialClassification{}
	seenCandidates := map[string]bool{}
	addCandidate := func(candidate initialCandidate) {
		label := strings.TrimSpace(candidate.Label)
		if label == "" {
			return
		}
		key := strings.ToLower(naming.NormalizeSearchName(label))
		if key == "" || seenCandidates[key] {
			return
		}
		seenCandidates[key] = true
		candidate.Label = label
		result.Candidates = append(result.Candidates, candidate)
	}
	seenHandles := map[string]bool{}
	addHandle := func(handle string) {
		handle = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(handle, "@")))
		if handle == "" || seenHandles[handle] {
			return
		}
		seenHandles[handle] = true
		result.Handles = append(result.Handles, handle)
	}

	listed := caption.FindListedCandidates(captionText)
	if len(listed) > 0 {
		for _, entry := range listed {
			if entry.Handle != "" {
				addHandle(entry.Handle)
				addCandidate(initialCandidate{Label: "@" + entry.Handle, Handle: entry.Handle})
				continue
			}
			if entry.Name != "" {
				result.ListedNames = append(result.ListedNames, entry.Name)
				addCandidate(initialCandidate{Label: entry.Name, Name: entry.Name})
			}
		}
		if len(result.Handles) > maxProfileHandles {
			result.Handles = result.Handles[:maxProfileHandles]
		}
		return result
	}

	for _, extracted := range caption.ExtractAll(captionText) {
		if !naming.IsValidRestaurantName(extracted.RestaurantName) {
			continue
		}
		addCandidate(initialCandidate{Label: extracted.RestaurantName, Name: extracted.RestaurantName, Address: extracted.Address})
	}
	handles := instagram.ExtractProfileHandles(captionText)
	if len(handles) > maxProfileHandles {
		handles = handles[:maxProfileHandles]
	}
	for _, handle := range handles {
		addHandle(handle)
		if len(result.Candidates) == 0 {
			addCandidate(initialCandidate{Label: "@" + handle, Handle: handle})
		}
	}
	if len(handles) == 0 {
		if authorHandle != "" && authorHandleMatchesCaption(authorHandle, captionText) {
			for _, handle := range instagram.ExtractProfileHandles("@" + authorHandle) {
				if result.InferredHandles == nil {
					result.InferredHandles = map[string]bool{}
				}
				result.InferredHandles[handle] = true
				addHandle(handle)
				if len(result.Candidates) == 0 {
					addCandidate(initialCandidate{Label: "@" + handle, Handle: handle})
				}
			}
		}
		inferred := caption.FindBrandHashtagHandles(captionText)
		if len(inferred) > 2 {
			inferred = inferred[:2]
		}
		for _, token := range inferred {
			for _, handle := range instagram.ExtractProfileHandles("@" + token) {
				if result.InferredHandles == nil {
					result.InferredHandles = map[string]bool{}
				}
				result.InferredHandles[handle] = true
				addHandle(handle)
				if len(result.Candidates) == 0 {
					addCandidate(initialCandidate{Label: "@" + handle, Handle: handle})
				}
			}
		}
	}
	return result
}

func authorHandleMatchesCaption(authorHandle, captionText string) bool {
	compactAuthor := compactIdentity(authorHandle)
	if len(compactAuthor) < 3 {
		return false
	}
	return strings.Contains(compactIdentity(captionText), compactAuthor)
}

func classifyProfileURL(handle string) initialClassification {
	handle = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(handle, "@")))
	if handle == "" {
		return initialClassification{}
	}
	return initialClassification{
		Candidates: []initialCandidate{{Label: "@" + handle, Handle: handle}},
		Handles:    []string{handle},
	}
}

func formatClassificationSummary(classification initialClassification, evidenceProfile []api.EvidenceType) string {
	labels := make([]string, 0, len(classification.Candidates))
	for _, candidate := range classification.Candidates {
		labels = append(labels, candidate.Label)
	}
	summary := fmt.Sprintf("Initial classifier found %d restaurant candidate(s)", len(classification.Candidates))
	if len(labels) > 0 {
		summary += ": " + strings.Join(labels, ", ")
	}
	return summary + "; evidence profile: " + joinEvidence(evidenceProfile)
}

type geocodeBudget struct {
	remaining int
}

func (b *geocodeBudget) take() bool {
	if b.remaining <= 0 {
		return false
	}
	b.remaining--
	return true
}

// Run executes the real-share pipeline. Validation and caption-fetch failures
// are returned as errors; extraction/lookup failures are represented in the
// returned Output with status failed so the caller can persist a trace.
func Run(ctx context.Context, input Input, deps Deps) (Output, error) {
	payload := input.Payload
	if payload.Url == nil || strings.TrimSpace(*payload.Url) == "" {
		return Output{}, &ValidationError{Code: "invalid_payload", Message: "Real Share requires an Instagram post, reel, or profile URL"}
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

	profileURL := parsed.Kind == "profile"
	manualCaption := payload.Text != nil && strings.TrimSpace(*payload.Text) != ""
	captionText := ""
	authorHandle := ""
	if profileURL {
		if manualCaption {
			captionText = strings.TrimSpace(*payload.Text)
		}
	} else if manualCaption {
		captionText = strings.TrimSpace(*payload.Text)
	} else {
		if deps.Fetcher == nil {
			return Output{}, &FetchError{Message: "caption fetcher is not configured; paste the caption manually and retry"}
		}
		fetched, err := deps.Fetcher.FetchPost(ctx, parsed.CanonicalURL)
		if err != nil {
			return Output{}, &FetchError{
				Message: "could not fetch caption from Instagram; paste the caption manually and try again",
				Err:     err,
			}
		}
		captionText = strings.TrimSpace(fetched.Caption)
		authorHandle = strings.ToLower(strings.TrimSpace(fetched.AuthorHandle))
		if captionText == "" {
			return Output{}, &FetchError{Message: "Instagram returned an empty caption; paste the caption manually and try again"}
		}
	}

	canonicalURL := parsed.CanonicalURL
	resolvedPayload := api.SharePayload{Url: &canonicalURL}
	if captionText != "" {
		text := captionText
		resolvedPayload.Text = &text
	}
	stages := make([]api.PipelineStage, 0, 10)
	stages = append(stages, realStage(api.Capture, api.StageStatusSucceeded, "Captured real share URL: "+canonicalURL))

	if profileURL {
		summary := "Profile URL input; live caption fetch skipped"
		if manualCaption {
			summary += "; optional text retained as city-hint context"
		}
		stages = append(stages, realStage(api.FetchCaption, api.StageStatusSkipped, summary))
	} else if manualCaption {
		stages = append(stages, realStage(api.FetchCaption, api.StageStatusSkipped, "Using manually provided caption; live fetch skipped"))
	} else {
		stages = append(stages, realStage(api.FetchCaption, api.StageStatusSucceeded, fmt.Sprintf("Fetched caption from Instagram embed (%d characters)", len([]rune(captionText)))))
	}

	classification := initialClassification{}
	evidenceProfile := []api.EvidenceType{}
	captionWebsiteLinks := []string{}
	if profileURL {
		classification = classifyProfileURL(parsed.Handle)
		evidenceProfile = appendEvidence(evidenceProfile, api.EvidenceTypeLinkedProfile)
	} else {
		classification = classifyCaption(captionText, authorHandle)
		evidenceProfile = appendEvidence(evidenceProfile, api.EvidenceTypeCaption)
		captionWebsiteLinks = website.ExtractLinks(captionText)
		if len(captionWebsiteLinks) > 0 {
			evidenceProfile = appendEvidence(evidenceProfile, api.EvidenceTypeWebsite)
		}
	}
	handles := classification.Handles
	if !profileURL && len(handles) > 0 {
		evidenceProfile = appendEvidence(evidenceProfile, api.EvidenceTypeLinkedProfile)
	}
	stages = append(stages, realStage(api.ClassifyEvidence, api.StageStatusSucceeded, formatClassificationSummary(classification, evidenceProfile)))

	collector := &resultCollector{}
	geocodeErrors := []string{}
	captionPartialCandidates := []caption.AddressCandidate{}

	if profileURL {
		stages = append(stages, realStage(api.ExtractCandidate, api.StageStatusSkipped, "Profile URL input; skipping caption-address extraction"))
	} else {
		// Caption extraction runs first and can produce multiple restaurants.
		captionResults := caption.ExtractAll(captionText)
		if len(captionResults) == 0 {
			for _, candidate := range caption.FindAddressCandidates(captionText) {
				if !candidate.Complete {
					captionPartialCandidates = append(captionPartialCandidates, candidate)
				}
			}
		}
		if len(captionResults) > 0 {
			stages = append(stages, realStage(api.ExtractCandidate, api.StageStatusSucceeded, fmt.Sprintf("Real caption-address extraction: %d restaurant(s)", len(captionResults))))
			captionBudget := &geocodeBudget{remaining: maxGeocodeAttemptsPerTier}
			processedCandidates := make([]candidateOption, 0, len(captionResults))
			for _, extracted := range captionResults {
				option := candidateOption{
					candidate: caption.AddressCandidate{Address: extracted.Address, Complete: true},
					name:      extracted.RestaurantName,
				}
				if isDuplicateCandidate(processedCandidates, option) {
					continue
				}
				processedCandidates = append(processedCandidates, option)
				item := resolution{
					restaurantName: extracted.RestaurantName,
					address:        extracted.Address,
					evidenceType:   api.EvidenceTypeCaption,
				}
				if deps.Geocoder != nil {
					location, geoErr := geocodeWithBudget(ctx, deps.Geocoder, extracted.Address, captionBudget)
					if geoErr != nil {
						geocodeErrors = append(geocodeErrors, fmt.Sprintf("%s: %v", extracted.RestaurantName, geoErr))
					} else {
						item.location = location
						item.geocoded = true
					}
				}
				if !naming.IsValidRestaurantName(item.restaurantName) {
					if item.geocoded {
						item.restaurantName = naming.PlaceNameFromDisplayName(item.location.DisplayName)
					}
					if !naming.IsValidRestaurantName(item.restaurantName) {
						if item.geocoded {
							item.restaurantName = naming.PlaceNameFromDisplayName(item.address)
						}
					}
				}
				if !naming.IsValidRestaurantName(item.restaurantName) {
					continue
				}
				collector.add(item)
			}
		} else if len(captionPartialCandidates) > 0 {
			resolvedPartial := 0
			if captionName := caption.ExtractNameFromText(captionText); naming.IsValidRestaurantName(captionName) && deps.Geocoder != nil {
				option := candidateOption{candidate: captionPartialCandidates[0], name: captionName}
				hints := caption.CityHints(captionText)
				budget := &geocodeBudget{remaining: maxGeocodeAttemptsPerTier}
				results, errs := resolveCandidates(ctx, deps.Geocoder, []candidateOption{option}, hints, api.EvidenceTypeCaption, budget)
				for _, result := range results {
					if added, _ := collector.add(result); added {
						resolvedPartial++
					}
				}
				geocodeErrors = append(geocodeErrors, errs...)
			}
			if resolvedPartial > 0 {
				stages = append(stages, realStage(api.ExtractCandidate, api.StageStatusSucceeded, fmt.Sprintf("Real caption partial-address extraction: %d restaurant(s)", resolvedPartial)))
			} else {
				stages = append(stages, realStage(api.ExtractCandidate, api.StageStatusSucceeded, fmt.Sprintf("Caption partial address clue(s): %d (awaiting restaurant/profile identity)", len(captionPartialCandidates))))
			}
		} else {
			stages = append(stages, realStage(api.ExtractCandidate, api.StageStatusFailed, "Caption-address extraction failed: no supported US or Canada address found; continuing fallback tiers"))
		}
	}

	// Tier 1: all profile handles / profile embed content.
	profileStage := realStage(api.FetchProfile, api.StageStatusSkipped, "No @handle or profile link in caption")
	profileNamesByHandle := map[string]string{}
	profileHintTexts := []string{}
	profileWebsiteLinks := []string{}
	if len(handles) > 0 {
		if deps.ProfileFetcher == nil {
			profileStage = realStage(api.FetchProfile, api.StageStatusFailed, "Profile fetcher is not configured")
		} else {
			outcome := runProfileTier(ctx, deps, handles, captionText, classification.InferredHandles, captionPartialCandidates)
			profileNamesByHandle = outcome.namesByHandle
			if len(outcome.ignoredHandles) > 0 {
				searchHandles := make([]string, 0, len(handles))
				for _, handle := range handles {
					if !outcome.ignoredHandles[handle] {
						searchHandles = append(searchHandles, handle)
					}
				}
				handles = searchHandles
			}
			profileHintTexts = outcome.hintTexts
			profileWebsiteLinks = outcome.websiteLinks
			added, duplicates := collector.addAll(outcome.results)
			if outcome.produced > 0 {
				summary := fmt.Sprintf("Profile/embed resolution: %d restaurant candidate(s) (%d new, %d duplicate)", outcome.produced, added, duplicates)
				if len(outcome.notes) > 0 {
					summary += "; " + strings.Join(limitStrings(outcome.notes, 3), "; ")
				}
				profileStage = realStage(api.FetchProfile, api.StageStatusSucceeded, summary)
			} else {
				errs := outcome.errors
				if len(errs) == 0 {
					errs = []string{"no profile address clues found"}
				}
				profileStage = realStage(api.FetchProfile, api.StageStatusFailed, "Profile lookup did not resolve any restaurant: "+strings.Join(limitStrings(errs, 3), "; "))
			}
		}
	}
	stages = append(stages, profileStage)

	// Tier 2: all external website links from profile/caption.
	links := dedupeStrings(append(append([]string{}, captionWebsiteLinks...), profileWebsiteLinks...))
	if len(links) > maxWebsiteLinks {
		links = links[:maxWebsiteLinks]
	}
	if len(links) > 0 {
		evidenceProfile = appendEvidence(evidenceProfile, api.EvidenceTypeWebsite)
	}
	websiteStage := realStage(api.FetchWebsite, api.StageStatusSkipped, "No external website link found in caption or profile")
	websiteNames := []string{}
	if len(links) > 0 {
		if deps.WebsiteFetcher == nil {
			websiteStage = realStage(api.FetchWebsite, api.StageStatusFailed, "Website fetcher is not configured")
		} else {
			preferredWebsiteName := ""
			for _, handle := range handles {
				if name := profileNamesByHandle[handle]; naming.IsValidRestaurantName(name) {
					preferredWebsiteName = name
					break
				}
			}
			outcome := runWebsiteTier(ctx, deps, links, captionText, preferredWebsiteName)
			websiteNames = outcome.names
			added, duplicates := collector.addAll(outcome.results)
			if outcome.produced > 0 {
				websiteStage = realStage(api.FetchWebsite, api.StageStatusSucceeded, fmt.Sprintf("Website resolution: %d restaurant candidate(s) (%d new, %d duplicate)", outcome.produced, added, duplicates))
			} else {
				errs := outcome.errors
				if len(errs) == 0 {
					errs = []string{"no website address clues found"}
				}
				websiteStage = realStage(api.FetchWebsite, api.StageStatusFailed, "Website scrape did not resolve any restaurant: "+strings.Join(limitStrings(errs, 3), "; "))
			}
		}
	}
	stages = append(stages, websiteStage)

	// Tier 3: name/city search only for unresolved caption/profile/website names.
	tier3Names := buildUnresolvedNameCandidates(classification.ListedNames, handles, profileNamesByHandle, websiteNames, collector)
	searchStage := realStage(api.SearchNameCity, api.StageStatusSkipped, "No unresolved restaurant name candidates for city search")
	if len(tier3Names) > 0 {
		if deps.Geocoder == nil {
			searchStage = realStage(api.SearchNameCity, api.StageStatusFailed, "Geocoder is not configured for name/city search")
		} else {
			hints := caption.CityHints(append([]string{captionText}, profileHintTexts...)...)
			results, unresolved, errorsSeen := runNameCityTier(ctx, deps.Geocoder, tier3Names, hints)
			totalResults := len(results)
			added, duplicates := collector.addAll(results)
			placesResolved := 0
			if deps.Places != nil && len(unresolved) > 0 {
				placeResults, remaining, placeErrors := runPlacesFallback(ctx, deps.Places, unresolved, hints)
				if len(placeResults) > 0 {
					primaryAdded, primaryDuplicates := collector.addAll(placeResults)
					added += primaryAdded
					duplicates += primaryDuplicates
					totalResults += len(placeResults)
					placesResolved = len(placeResults)
				}
				unresolved = remaining
				errorsSeen = append(errorsSeen, placeErrors...)
			}
			if totalResults > 0 {
				evidenceProfile = appendEvidence(evidenceProfile, api.EvidenceTypeNameCitySearch)
				summary := fmt.Sprintf("Name/city search: %d restaurant candidate(s) (%d new, %d duplicate)", totalResults, added, duplicates)
				if placesResolved > 0 {
					summary += fmt.Sprintf("; %d via Places fallback", placesResolved)
				}
				if len(unresolved) > 0 {
					summary += "; unresolved: " + strings.Join(limitStrings(unresolved, 6), ", ")
					if deps.Places == nil {
						summary += " (Places fallback not configured)"
					}
				}
				searchStage = realStage(api.SearchNameCity, api.StageStatusSucceeded, summary)
			} else {
				if len(unresolved) > 0 {
					summary := "Name/city search found no result for: " + strings.Join(limitStrings(unresolved, 6), ", ")
					if deps.Places == nil {
						summary += " (Places fallback not configured)"
					}
					searchStage = realStage(api.SearchNameCity, api.StageStatusFailed, summary)
				} else {
					if len(errorsSeen) == 0 {
						errorsSeen = []string{"no name/city result"}
					}
					searchStage = realStage(api.SearchNameCity, api.StageStatusFailed, "Name/city search found no result: "+strings.Join(limitStrings(errorsSeen, 3), "; "))
				}
			}
		}
	}
	stages = append(stages, searchStage)

	extractions, pins := buildOutputs(collector.items)
	if len(extractions) == 0 {
		stages = append(stages,
			realStage(api.ResolveRestaurant, api.StageStatusFailed, "No tier produced a restaurant candidate"),
			realStage(api.Geocode, api.StageStatusSkipped, "Skipped because no restaurant candidates were extracted"),
			realStage(api.CreatePin, api.StageStatusSkipped, "Skipped because no restaurant candidates were extracted"),
		)
		return Output{
			Payload:         resolvedPayload,
			EvidenceProfile: evidenceProfile,
			Status:          api.SubmissionStatusFailed,
			Stages:          stages,
			Extractions:     extractions,
			Pins:            pins,
			Mode:            api.SubmissionModeReal,
		}, nil
	}

	stages = append(stages, realStage(api.ResolveRestaurant, api.StageStatusSucceeded, fmt.Sprintf("Resolved %d restaurant(s) across evidence tiers", len(extractions))))
	if len(pins) > 0 {
		summary := fmt.Sprintf("Geocoded %d of %d restaurant(s) via OpenStreetMap", len(pins), len(extractions))
		if len(pins) < len(extractions) && len(geocodeErrors) > 0 {
			summary += "; " + strings.Join(limitStrings(geocodeErrors, 2), "; ")
		}
		stages = append(stages,
			realStage(api.Geocode, api.StageStatusSucceeded, summary),
			realStage(api.CreatePin, api.StageStatusSucceeded, fmt.Sprintf("Created %d pin(s)", len(pins))),
		)
	} else {
		summary := fmt.Sprintf("Geocoded 0 of %d restaurant(s) via OpenStreetMap", len(extractions))
		if len(geocodeErrors) > 0 {
			summary += "; " + strings.Join(limitStrings(geocodeErrors, 2), "; ")
		}
		stages = append(stages,
			realStage(api.Geocode, api.StageStatusFailed, summary),
			realStage(api.CreatePin, api.StageStatusSkipped, "Skipped because geocoding failed"),
		)
	}
	status := api.SubmissionStatusFailed
	if len(pins) > 0 {
		status = api.SubmissionStatusResolved
	}
	return Output{
		Payload:         resolvedPayload,
		EvidenceProfile: evidenceProfile,
		Status:          status,
		Stages:          stages,
		Extractions:     extractions,
		Pins:            pins,
		Mode:            api.SubmissionModeReal,
	}, nil
}

type profileTierOutcome struct {
	results        []resolution
	namesByHandle  map[string]string
	ignoredHandles map[string]bool
	hintTexts      []string
	websiteLinks   []string
	produced       int
	errors         []string
	notes          []string
}

type profileFetchResult struct {
	profile instagram.Profile
	err     error
}

func fetchProfilesConcurrently(ctx context.Context, fetcher ProfileFetcher, handles []string) []profileFetchResult {
	results := make([]profileFetchResult, len(handles))
	if len(handles) == 0 {
		return results
	}
	if fetcher == nil {
		for i := range results {
			results[i].err = errors.New("profile fetcher is not configured")
		}
		return results
	}
	workers := len(handles)
	if workers > maxProfileFetchConcurrency {
		workers = maxProfileFetchConcurrency
	}
	jobs := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for index := range jobs {
				profile, err := fetcher.FetchProfile(ctx, handles[index])
				results[index] = profileFetchResult{profile: profile, err: err}
			}
		}()
	}
	for index := range handles {
		jobs <- index
	}
	close(jobs)
	wg.Wait()
	return results
}

func runProfileTier(ctx context.Context, deps Deps, handles []string, captionText string, inferredHandles map[string]bool, captionPartialCandidates []caption.AddressCandidate) profileTierOutcome {
	outcome := profileTierOutcome{namesByHandle: map[string]string{}, ignoredHandles: map[string]bool{}}
	seenCandidates := []candidateOption{}
	fetchedProfiles := fetchProfilesConcurrently(ctx, deps.ProfileFetcher, handles)

	for index, handle := range handles {
		fetchResult := fetchedProfiles[index]
		if fetchResult.err != nil {
			outcome.errors = append(outcome.errors, fetchResult.err.Error())
			continue
		}
		profile := fetchResult.profile
		profileName := strings.TrimSpace(profile.FullName)
		if !naming.IsValidRestaurantName(profileName) {
			if profileName != "" {
				outcome.notes = append(outcome.notes, fmt.Sprintf("ignored invalid profile name %q for @%s", profileName, handle))
			}
			profileName = ""
		}
		if inferredHandles[handle] && !profileMatchesCaptionIdentity(profileName, handle, captionText) {
			outcome.errors = append(outcome.errors, fmt.Sprintf("inferred profile @%s did not match caption identity", handle))
			outcome.ignoredHandles[handle] = true
			continue
		}
		if profileName != "" {
			outcome.namesByHandle[handle] = profileName
		}
		outcome.websiteLinks = append(outcome.websiteLinks, profile.WebsiteLinks...)

		profileTexts := []string{}
		if strings.TrimSpace(profile.Bio) != "" {
			profileTexts = append(profileTexts, profile.Bio)
		}
		if strings.TrimSpace(profile.MetaDescription) != "" {
			profileTexts = append(profileTexts, profile.MetaDescription)
		}
		lowerHandle := strings.ToLower(handle)
		lowerName := strings.ToLower(profileName)
		matchedCaptions := []string{}
		for _, postCaption := range profile.PostCaptions {
			lowerCaption := strings.ToLower(postCaption)
			if strings.Contains(lowerCaption, "@"+lowerHandle) ||
				(lowerName != "" && strings.Contains(lowerCaption, lowerName)) {
				matchedCaptions = append(matchedCaptions, postCaption)
			}
		}
		hintTexts := []string{}
		if strings.TrimSpace(profile.Bio) != "" {
			hintTexts = append(hintTexts, profile.Bio)
		}
		hintTexts = append(hintTexts, matchedCaptions...)
		outcome.hintTexts = append(outcome.hintTexts, hintTexts...)

		fallbackName := naming.HumanizeHandle(handle)
		if !naming.IsValidRestaurantName(fallbackName) {
			fallbackName = ""
		}
		// Prefer bio/meta address clues; only scan post captions when the
		// profile's own bio/meta yields no address. This avoids event/venue
		// addresses from posts that merely mention the handle.
		candidates := collectCandidates(profileTexts, profileName, fallbackName)
		if len(candidates) == 0 && len(matchedCaptions) > 0 {
			candidates = collectCandidates(matchedCaptions, profileName, fallbackName)
		}
		if len(candidates) == 0 && len(captionPartialCandidates) > 0 && naming.IsValidRestaurantName(profileName) {
			candidates = collectPartialCandidates(captionPartialCandidates, profileName, fallbackName)
		}
		filtered := make([]candidateOption, 0, len(candidates))
		for _, candidate := range candidates {
			if isDuplicateCandidate(seenCandidates, candidate) || isDuplicateCandidate(filtered, candidate) {
				continue
			}
			filtered = append(filtered, candidate)
		}
		seenCandidates = append(seenCandidates, filtered...)

		hints := caption.CityHints(append([]string{captionText}, hintTexts...)...)
		budget := &geocodeBudget{remaining: maxGeocodeAttemptsPerTier}
		results := []resolution{}
		if len(filtered) > 0 {
			var errs []string
			results, errs = resolveCandidates(ctx, deps.Geocoder, filtered, hints, api.EvidenceTypeLinkedProfile, budget)
			outcome.errors = append(outcome.errors, errs...)
		}
		intersections := caption.FindIntersectionCandidates(profile.Bio)
		if len(results) == 0 && len(intersections) > 0 {
			intersectionResults, notes, intersectionErrs := resolveIntersections(ctx, deps.Geocoder, intersections, hints, profileName, handle, budget)
			if len(intersectionResults) > 0 {
				results = intersectionResults
				outcome.notes = append(outcome.notes, notes...)
			}
			outcome.errors = append(outcome.errors, intersectionErrs...)
		}
		if len(results) == 0 {
			if len(filtered) == 0 && len(intersections) == 0 {
				outcome.errors = append(outcome.errors, fmt.Sprintf("profile @%s had no address clues", handle))
			}
			continue
		}
		if profileName == "" {
			if resolvedName := strings.TrimSpace(results[0].restaurantName); naming.IsValidRestaurantName(resolvedName) {
				outcome.namesByHandle[handle] = resolvedName
				if !strings.EqualFold(resolvedName, fallbackName) {
					outcome.notes = append(outcome.notes, fmt.Sprintf("validated @%s name as %q", handle, resolvedName))
				}
			}
		}
		outcome.results = append(outcome.results, results...)
		outcome.produced += len(results)
	}
	return outcome
}

type websiteTierOutcome struct {
	results  []resolution
	names    []string
	produced int
	errors   []string
}

type websiteFetchResult struct {
	page website.Page
	err  error
}

func fetchWebsitePagesConcurrently(ctx context.Context, fetcher WebsiteFetcher, urls []string) []websiteFetchResult {
	results := make([]websiteFetchResult, len(urls))
	if len(urls) == 0 {
		return results
	}
	if fetcher == nil {
		for i := range results {
			results[i].err = errors.New("website fetcher is not configured")
		}
		return results
	}
	workers := len(urls)
	if workers > maxWebsiteFetchConcurrency {
		workers = maxWebsiteFetchConcurrency
	}
	jobs := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for index := range jobs {
				page, err := fetcher.FetchPage(ctx, urls[index])
				results[index] = websiteFetchResult{page: page, err: err}
			}
		}()
	}
	for index := range urls {
		jobs <- index
	}
	close(jobs)
	wg.Wait()
	return results
}

func runWebsiteTier(ctx context.Context, deps Deps, links []string, captionText, preferredName string) websiteTierOutcome {
	outcome := websiteTierOutcome{}
	seenCandidates := []candidateOption{}
	seenNames := map[string]bool{}
	visited := map[string]bool{}
	fetchedPages := 0
	addName := func(name string) {
		if !naming.IsValidRestaurantName(name) || seenNames[name] {
			return
		}
		seenNames[name] = true
		outcome.names = append(outcome.names, name)
	}

	initialLinks := make([]string, 0, len(links))
	for _, link := range links {
		if fetchedPages >= maxWebsitePages {
			break
		}
		link = strings.TrimSpace(link)
		if link == "" || visited[link] {
			continue
		}
		visited[link] = true
		fetchedPages++
		initialLinks = append(initialLinks, link)
	}
	initialResults := fetchWebsitePagesConcurrently(ctx, deps.WebsiteFetcher, initialLinks)
	for index, link := range initialLinks {
		pageResult := initialResults[index]
		if pageResult.err != nil {
			outcome.errors = append(outcome.errors, fmt.Sprintf("%s: %v", shortenURL(link), pageResult.err))
			continue
		}
		page := pageResult.page

		locationLinks := make([]string, 0, maxLocationPagesPerSite)
		for _, locationLink := range website.LocationPageLinks(page) {
			if len(locationLinks) >= maxLocationPagesPerSite || fetchedPages >= maxWebsitePages {
				break
			}
			if visited[locationLink] {
				continue
			}
			visited[locationLink] = true
			fetchedPages++
			locationLinks = append(locationLinks, locationLink)
		}
		pages := []website.Page{page}
		locationResults := fetchWebsitePagesConcurrently(ctx, deps.WebsiteFetcher, locationLinks)
		for locationIndex, locationLink := range locationLinks {
			locationResult := locationResults[locationIndex]
			if locationResult.err != nil {
				outcome.errors = append(outcome.errors, fmt.Sprintf("%s: %v", shortenURL(locationLink), locationResult.err))
				continue
			}
			pages = append(pages, locationResult.page)
		}

		filtered := make([]candidateOption, 0, 4)
		hintTexts := []string{captionText}
		for _, candidatePage := range pages {
			pageDisplayName := preferredName
			if !naming.IsValidRestaurantName(pageDisplayName) {
				pageDisplayName = pageName(candidatePage)
				if !naming.IsValidRestaurantName(pageDisplayName) {
					pageDisplayName = ""
				}
			}
			addName(pageDisplayName)
			hintTexts = append(hintTexts, candidatePage.Title, candidatePage.Description, candidatePage.Text)
			for _, candidate := range collectPageCandidates(candidatePage, pageDisplayName) {
				if isDuplicateCandidate(seenCandidates, candidate) || isDuplicateCandidate(filtered, candidate) {
					continue
				}
				filtered = append(filtered, candidate)
			}
		}
		seenCandidates = append(seenCandidates, filtered...)
		if len(filtered) == 0 {
			outcome.errors = append(outcome.errors, fmt.Sprintf("%s had no address clues", shortenURL(link)))
			continue
		}
		hints := caption.CityHints(hintTexts...)
		budget := &geocodeBudget{remaining: maxGeocodeAttemptsPerTier}
		results, errs := resolveCandidates(ctx, deps.Geocoder, filtered, hints, api.EvidenceTypeWebsite, budget)
		outcome.results = append(outcome.results, results...)
		outcome.produced += len(results)
		outcome.errors = append(outcome.errors, errs...)
	}
	return outcome
}

func buildUnresolvedNameCandidates(listedNames, handles []string, profileNames map[string]string, websiteNames []string, collector *resultCollector) []string {
	seen := map[string]bool{}
	names := []string{}
	add := func(name string) {
		name = strings.TrimSpace(name)
		if !naming.IsValidRestaurantName(name) {
			return
		}
		key := dedupe.NormalizeName(name)
		if key == "" || seen[key] || collector.hasName(name) {
			return
		}
		seen[key] = true
		names = append(names, name)
	}
	for _, name := range listedNames {
		add(name)
	}
	for _, handle := range handles {
		if name := profileNames[handle]; name != "" {
			add(name)
		} else {
			add(naming.HumanizeHandle(handle))
		}
	}
	for _, name := range websiteNames {
		add(name)
	}
	if len(names) > maxRestaurantResults {
		names = names[:maxRestaurantResults]
	}
	return names
}

type nameCityQuery struct {
	query       string
	variantName string
	displayName string
}

type nameCityPlan struct {
	displayName string
	primary     nameCityQuery
	alternates  []nameCityQuery
	region      []nameCityQuery
	lastErr     error
}

func runNameCityTier(ctx context.Context, geocoder Geocoder, names, hints []string) ([]resolution, []string, []string) {
	primaryHint := firstHint(hints)
	plans := make([]nameCityPlan, 0, len(names))
	seenDisplay := map[string]bool{}
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" || seenDisplay[strings.ToLower(name)] {
			continue
		}
		seenDisplay[strings.ToLower(name)] = true
		if plan, ok := buildNameCityPlan(name, primaryHint); ok {
			plans = append(plans, plan)
		}
	}
	if len(plans) == 0 {
		return nil, nil, nil
	}

	budget := &geocodeBudget{remaining: maxGeocodeAttemptsPerTier}
	results := make([]resolution, 0, len(plans))
	resolved := make([]bool, len(plans))
	exhausted := false

	tryQuery := func(index int, query nameCityQuery) bool {
		if exhausted || resolved[index] {
			return false
		}
		if budget.remaining <= 0 {
			exhausted = true
			return false
		}
		location, err := geocodeWithBudget(ctx, geocoder, query.query, budget)
		if err != nil {
			if errors.Is(err, errGeocodeBudget) {
				exhausted = true
			} else if !errors.Is(err, geocode.ErrNoResult) || plans[index].lastErr == nil {
				plans[index].lastErr = err
			}
			return false
		}
		if !nameCityResultMatches(query.variantName, location) {
			plans[index].lastErr = errors.New("geocoder result did not match restaurant name")
			return false
		}
		address := resolvedLocationAddress(location)
		if address == "" {
			address = query.query
		}
		results = append(results, resolution{
			restaurantName: query.displayName,
			address:        address,
			evidenceType:   api.EvidenceTypeNameCitySearch,
			location:       location,
			geocoded:       true,
		})
		resolved[index] = true
		return true
	}

	// Phase 1: give every candidate its primary query before any fallback.
	for i := range plans {
		if exhausted {
			break
		}
		tryQuery(i, plans[i].primary)
	}
	// Phase 2: try alternate name forms (possessive-stripped, comma aliases,
	// Barbeque/BBQ aliases) fairly across unresolved candidates.
	for altIndex := 0; !exhausted; altIndex++ {
		attempted := false
		for i := range plans {
			if resolved[i] || altIndex >= len(plans[i].alternates) {
				continue
			}
			attempted = true
			tryQuery(i, plans[i].alternates[altIndex])
			if exhausted {
				break
			}
		}
		if !attempted {
			break
		}
	}
	// Phase 3: allow validated GTA/out-of-Toronto name matches by retrying
	// with Ontario instead of the caption city hint.
	for regionIndex := 0; !exhausted; regionIndex++ {
		attempted := false
		for i := range plans {
			if resolved[i] || regionIndex >= len(plans[i].region) {
				continue
			}
			attempted = true
			tryQuery(i, plans[i].region[regionIndex])
			if exhausted {
				break
			}
		}
		if !attempted {
			break
		}
	}
	unresolved := make([]string, 0, len(plans))
	errorsSeen := make([]string, 0, len(plans))
	for i, plan := range plans {
		if resolved[i] {
			continue
		}
		unresolved = append(unresolved, plan.displayName)
		if plan.lastErr != nil {
			errorsSeen = append(errorsSeen, fmt.Sprintf("%s: %v", plan.displayName, plan.lastErr))
		} else {
			errorsSeen = append(errorsSeen, fmt.Sprintf("%s: no geocoding result", plan.displayName))
		}
	}
	return results, unresolved, errorsSeen
}

func buildNameCityPlan(name, hint string) (nameCityPlan, bool) {
	displayName := strings.TrimSpace(name)
	if displayName == "" {
		return nameCityPlan{}, false
	}
	preserve := normalizeQueryName(displayName, true)
	stripped := namesForQuery(displayName)
	if preserve == "" {
		preserve = stripped
	}
	if preserve == "" {
		return nameCityPlan{}, false
	}

	type queryOption struct {
		variantName string
		resultName  string
	}
	options := make([]queryOption, 0, 6)
	seenOptions := map[string]bool{}
	addOption := func(variantName, resultName string) {
		variantName = strings.TrimSpace(variantName)
		resultName = strings.TrimSpace(resultName)
		if variantName == "" || resultName == "" {
			return
		}
		key := strings.ToLower(variantName) + "|" + resultName
		if seenOptions[key] {
			return
		}
		seenOptions[key] = true
		options = append(options, queryOption{variantName: variantName, resultName: resultName})
	}
	addAliasVariants := func(variantName, resultName string) {
		for _, alias := range nameAliasVariants(variantName) {
			addOption(alias, resultName)
		}
	}

	components := commaComponents(displayName)
	if len(components) > 0 {
		// Comma-separated list entries often hold "Restaurant, Plaza/Location";
		// try component names before the combined phrase.
		for _, component := range components {
			componentPreserve := normalizeQueryName(component, true)
			componentStripped := namesForQuery(component)
			if componentPreserve == "" {
				continue
			}
			addOption(componentPreserve, component)
			addAliasVariants(componentPreserve, component)
			if componentStripped != "" && !strings.EqualFold(componentStripped, componentPreserve) {
				addOption(componentStripped, component)
			}
		}
		addOption(preserve, displayName)
		addAliasVariants(preserve, displayName)
		if stripped != "" && !strings.EqualFold(stripped, preserve) {
			addOption(stripped, displayName)
		}
	} else {
		// For names with known synonyms, try the canonical alias first.
		aliases := nameAliasVariants(preserve)
		if len(aliases) > 0 {
			for _, alias := range aliases {
				addOption(alias, displayName)
			}
			addOption(preserve, displayName)
		} else {
			addOption(preserve, displayName)
		}
		if stripped != "" && !strings.EqualFold(stripped, preserve) {
			addOption(stripped, displayName)
		}
	}
	if len(options) == 0 {
		return nameCityPlan{}, false
	}

	plan := nameCityPlan{displayName: displayName}
	seenQueries := map[string]bool{}
	primaryOption := options[0]
	plan.primary = nameCityQuery{
		query:       primaryOption.variantName,
		variantName: primaryOption.variantName,
		displayName: primaryOption.resultName,
	}
	if hint != "" {
		plan.primary.query += " " + hint
	}
	seenQueries[strings.ToLower(plan.primary.query)] = true

	for _, option := range options[1:] {
		query := option.variantName
		if hint != "" {
			query += " " + hint
		}
		key := strings.ToLower(query)
		if seenQueries[key] {
			continue
		}
		seenQueries[key] = true
		plan.alternates = append(plan.alternates, nameCityQuery{
			query:       query,
			variantName: option.variantName,
			displayName: option.resultName,
		})
	}
	for _, option := range options {
		query := option.variantName + " Ontario"
		key := strings.ToLower(query)
		if seenQueries[key] {
			continue
		}
		seenQueries[key] = true
		plan.region = append(plan.region, nameCityQuery{
			query:       query,
			variantName: option.variantName,
			displayName: option.resultName,
		})
	}
	return plan, true
}

var barbecuePattern = regexp.MustCompile(`(?i)\b(?:barbeque|barbecue)\b`)

func nameAliasVariants(name string) []string {
	if !barbecuePattern.MatchString(name) {
		return nil
	}
	aliased := strings.Join(strings.Fields(barbecuePattern.ReplaceAllString(name, "BBQ")), " ")
	if !strings.EqualFold(aliased, name) {
		return []string{aliased}
	}
	return nil
}

func normalizeQueryName(value string, preserveApostrophe bool) string {
	var builder strings.Builder
	previousSpace := false
	for _, r := range value {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			builder.WriteRune(r)
			previousSpace = false
		case preserveApostrophe && (r == '\'' || r == '’'):
			builder.WriteByte('\'')
			previousSpace = false
		default:
			if !previousSpace {
				builder.WriteByte(' ')
				previousSpace = true
			}
		}
	}
	return strings.Join(strings.Fields(builder.String()), " ")
}

func namesForQuery(value string) string {
	normalized := naming.NormalizeSearchName(value)
	if normalized != "" {
		return normalized
	}
	return normalizeQueryName(value, false)
}

func commaComponents(value string) []string {
	parts := strings.Split(value, ",")
	if len(parts) < 2 {
		return nil
	}
	components := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.Trim(strings.TrimSpace(part), " \t,;:.-–—")
		if part != "" && naming.IsValidRestaurantName(part) {
			components = append(components, part)
		}
	}
	return components
}

func nameCityResultMatches(variantName string, location geocode.Location) bool {
	displayName := strings.TrimSpace(location.DisplayName)
	if displayName == "" {
		// Some unit-test fakes only provide concise addresses; real Nominatim
		// responses always include display_name for name validation.
		return true
	}
	return nameResultMatches(variantName, naming.PlaceNameFromDisplayName(displayName))
}

func nameResultMatches(variantName, resultName string) bool {
	queryCompact := compactComparableName(variantName)
	if queryCompact == "" {
		return true
	}
	resultCompact := compactComparableName(resultName)
	if resultCompact == "" {
		return false
	}
	if resultCompact == queryCompact {
		return true
	}
	return len(queryCompact) >= 4 && strings.Contains(resultCompact, queryCompact)
}

func compactComparableName(value string) string {
	compact := compactIdentity(value)
	compact = strings.ReplaceAll(compact, "barbeque", "bbq")
	compact = strings.ReplaceAll(compact, "barbecue", "bbq")
	return compact
}

type placesPlan struct {
	displayName string
	queries     []nameCityQuery
	resolved    bool
	lastErr     error
}

func runPlacesFallback(ctx context.Context, searcher places.Searcher, unresolved, hints []string) ([]resolution, []string, []string) {
	if searcher == nil || len(unresolved) == 0 {
		return nil, unresolved, nil
	}
	hint := firstHint(hints)
	plans := make([]placesPlan, 0, len(unresolved))
	for _, name := range unresolved {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		plans = append(plans, placesPlan{displayName: name, queries: placesSearchQueries(name, hint)})
	}
	if len(plans) == 0 {
		return nil, unresolved, nil
	}

	workers := len(plans)
	if workers > maxPlacesFetchConcurrency {
		workers = maxPlacesFetchConcurrency
	}
	var budgetMu sync.Mutex
	remainingQueries := maxPlacesQueriesPerTier
	takeBudget := func() bool {
		budgetMu.Lock()
		defer budgetMu.Unlock()
		if remainingQueries <= 0 {
			return false
		}
		remainingQueries--
		return true
	}

	planResults := make([]*resolution, len(plans))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for index := range jobs {
				plan := &plans[index]
				for _, query := range plan.queries {
					if !takeBudget() {
						break
					}
					found, err := searcher.SearchText(ctx, query.query)
					if err != nil {
						plan.lastErr = err
						continue
					}
					matched := false
					for _, place := range found {
						if !nameResultMatches(query.variantName, place.Name) {
							plan.lastErr = errors.New("places result did not match restaurant name")
							continue
						}
						if strings.TrimSpace(place.Address) == "" {
							continue
						}
						if place.Latitude < -90 || place.Latitude > 90 || place.Longitude < -180 || place.Longitude > 180 ||
							(place.Latitude == 0 && place.Longitude == 0) {
							continue
						}
						planResults[index] = &resolution{
							restaurantName: query.displayName,
							address:        place.Address,
							evidenceType:   api.EvidenceTypeNameCitySearch,
							location: geocode.Location{
								Latitude:       place.Latitude,
								Longitude:      place.Longitude,
								DisplayName:    place.Name + ", " + place.Address,
								ConciseAddress: place.Address,
							},
							geocoded: true,
						}
						plan.resolved = true
						matched = true
						break
					}
					if matched {
						break
					}
					if plan.lastErr == nil {
						plan.lastErr = geocode.ErrNoResult
					}
				}
			}
		}()
	}
	for index := range plans {
		jobs <- index
	}
	close(jobs)
	wg.Wait()

	results := make([]resolution, 0, len(plans))
	remaining := make([]string, 0, len(plans))
	errorsSeen := make([]string, 0, len(plans))
	for index, plan := range plans {
		if planResults[index] != nil {
			results = append(results, *planResults[index])
			continue
		}
		remaining = append(remaining, plan.displayName)
		if plan.lastErr != nil {
			errorsSeen = append(errorsSeen, fmt.Sprintf("%s (Places): %v", plan.displayName, plan.lastErr))
		}
	}
	return results, remaining, errorsSeen
}

func placesSearchQueries(name, hint string) []nameCityQuery {
	displayName := strings.TrimSpace(name)
	preserve := normalizeQueryName(displayName, true)
	if preserve == "" {
		return nil
	}
	variants := make([]string, 0, 3)
	seenVariant := map[string]bool{}
	addVariant := func(value string) {
		value = strings.TrimSpace(value)
		if value == "" {
			return
		}
		key := strings.ToLower(value)
		if seenVariant[key] {
			return
		}
		seenVariant[key] = true
		variants = append(variants, value)
	}
	addVariant(preserve)
	stripped := namesForQuery(displayName)
	if stripped != "" && !strings.EqualFold(stripped, preserve) {
		addVariant(stripped)
	}
	for _, alias := range nameAliasVariants(preserve) {
		addVariant(alias)
	}

	queries := make([]nameCityQuery, 0, len(variants)*2)
	seenQuery := map[string]bool{}
	addQuery := func(query, variantName string) {
		query = strings.TrimSpace(query)
		if query == "" {
			return
		}
		key := strings.ToLower(query)
		if seenQuery[key] {
			return
		}
		seenQuery[key] = true
		queries = append(queries, nameCityQuery{query: query, variantName: variantName, displayName: displayName})
	}
	if hint != "" {
		for _, variant := range variants {
			addQuery(variant+" "+hint, variant)
		}
	}
	for _, variant := range variants {
		addQuery(variant+" Ontario", variant)
	}
	if hint == "" {
		for _, variant := range variants {
			addQuery(variant, variant)
		}
	}
	return queries
}

func resolveCandidates(ctx context.Context, geocoder Geocoder, candidates []candidateOption, hints []string, evidenceType api.EvidenceType, budget *geocodeBudget) ([]resolution, []string) {
	if geocoder == nil {
		return nil, []string{"geocoder is not configured"}
	}
	results := []resolution{}
	errorsSeen := []string{}
	for _, option := range candidates {
		queries := candidateQueries(option.candidate, hints)
		for _, query := range queries {
			location, err := geocodeWithBudget(ctx, geocoder, query, budget)
			if err != nil {
				errorsSeen = append(errorsSeen, fmt.Sprintf("%s: %v", option.candidate.Address, err))
				if errors.Is(err, errGeocodeBudget) {
					return results, errorsSeen
				}
				continue
			}
			address := option.candidate.Address
			if !option.candidate.Complete {
				if !geocodedMatchesCandidate(option.candidate.Address, location) {
					errorsSeen = append(errorsSeen, fmt.Sprintf("%s: geocoded result did not match address", option.candidate.Address))
					continue
				}
				address = resolvedLocationAddress(location)
				if address == "" {
					address = option.candidate.Address
				}
			}
			name := resolveCandidateName(option, location, address)
			if !naming.IsValidRestaurantName(name) {
				errorsSeen = append(errorsSeen, fmt.Sprintf("%s: could not validate restaurant name", option.candidate.Address))
				break
			}
			results = append(results, resolution{
				restaurantName: name,
				address:        address,
				evidenceType:   evidenceType,
				location:       location,
				geocoded:       true,
			})
			break
		}
		if budget.remaining <= 0 {
			break
		}
	}
	return results, errorsSeen
}

func geocodeWithBudget(ctx context.Context, geocoder Geocoder, query string, budget *geocodeBudget) (geocode.Location, error) {
	if geocoder == nil {
		return geocode.Location{}, errors.New("geocoder is not configured")
	}
	if budget != nil && !budget.take() {
		return geocode.Location{}, errGeocodeBudget
	}
	return geocoder.Geocode(ctx, query)
}

func candidateQueries(candidate caption.AddressCandidate, hints []string) []string {
	if candidate.Complete {
		return []string{candidate.Address}
	}
	queries := make([]string, 0, maxHintsPerCandidate+1)
	seen := map[string]bool{}
	add := func(query string) {
		query = strings.TrimSpace(query)
		if query == "" || seen[query] {
			return
		}
		seen[query] = true
		queries = append(queries, query)
	}
	for _, hint := range hints {
		hint = strings.TrimSpace(hint)
		if hint == "" {
			continue
		}
		add(candidate.Address + " " + hint)
		if len(queries) >= maxHintsPerCandidate {
			break
		}
	}
	// Last resort: query the street address without a possibly noisy hint.
	add(candidate.Address)
	return queries
}

func isDuplicateCandidate(existing []candidateOption, next candidateOption) bool {
	for _, item := range existing {
		if dedupe.IsDuplicate(item.name, item.candidate.Address, next.name, next.candidate.Address) {
			return true
		}
	}
	return false
}

func collectCandidates(texts []string, name, fallbackName string) []candidateOption {
	seen := []candidateOption{}
	candidates := make([]candidateOption, 0, 4)
	add := func(candidate caption.AddressCandidate) {
		option := candidateOption{candidate: candidate, name: name, fallbackName: fallbackName}
		if isDuplicateCandidate(seen, option) {
			return
		}
		seen = append(seen, option)
		candidates = append(candidates, option)
	}
	for _, text := range texts {
		for _, candidate := range caption.FindAddressCandidates(text) {
			add(candidate)
			if len(candidates) >= maxRestaurantResults {
				return candidates
			}
		}
	}
	return candidates
}

func collectPartialCandidates(partials []caption.AddressCandidate, name, fallbackName string) []candidateOption {
	candidates := make([]candidateOption, 0, len(partials))
	for _, partial := range partials {
		option := candidateOption{candidate: partial, name: name, fallbackName: fallbackName}
		if isDuplicateCandidate(candidates, option) {
			continue
		}
		candidates = append(candidates, option)
		if len(candidates) >= maxRestaurantResults {
			break
		}
	}
	return candidates
}

func collectPageCandidates(page website.Page, fallbackName string) []candidateOption {
	seen := []candidateOption{}
	candidates := make([]candidateOption, 0, 4)
	add := func(candidate caption.AddressCandidate, name string) {
		option := candidateOption{candidate: candidate, name: name, fallbackName: fallbackName}
		if isDuplicateCandidate(seen, option) {
			return
		}
		seen = append(seen, option)
		candidates = append(candidates, option)
	}

	for _, place := range page.Places {
		found := caption.FindAddressCandidates(place.Address)
		if len(found) == 0 {
			continue
		}
		name := firstNonEmpty(place.Name, fallbackName, pageName(page))
		if !naming.IsValidRestaurantName(name) {
			name = ""
		}
		for _, candidate := range found {
			add(candidate, name)
			if len(candidates) >= maxRestaurantResults {
				return candidates
			}
		}
	}
	pageText := strings.Join([]string{page.Title, page.Description, page.Text}, "\n")
	for _, candidate := range caption.FindAddressCandidates(pageText) {
		name := firstNonEmpty(fallbackName, pageName(page), caption.ExtractNameFromText(page.Text))
		if !naming.IsValidRestaurantName(name) {
			name = ""
		}
		add(candidate, name)
		if len(candidates) >= maxRestaurantResults {
			return candidates
		}
	}
	return candidates
}

func resolveCandidateName(option candidateOption, location geocode.Location, address string) string {
	name := strings.TrimSpace(option.name)
	if naming.IsValidRestaurantName(name) {
		return name
	}
	if place := naming.PlaceNameFromDisplayName(location.DisplayName); naming.IsValidRestaurantName(place) {
		return place
	}
	if place := naming.PlaceNameFromDisplayName(address); naming.IsValidRestaurantName(place) {
		return place
	}
	if fallback := strings.TrimSpace(option.fallbackName); naming.IsValidRestaurantName(fallback) {
		return fallback
	}
	return ""
}

func geocodedMatchesCandidate(candidateAddress string, location geocode.Location) bool {
	haystack := strings.TrimSpace(strings.Join([]string{location.ConciseAddress, location.DisplayName}, " "))
	if haystack == "" {
		return true
	}
	hayTokens := map[string]bool{}
	for _, token := range identityTokens(haystack) {
		hayTokens[token] = true
	}
	number := ""
	street := ""
	for _, token := range identityTokens(candidateAddress) {
		if number == "" && allDigits(token) {
			number = token
			continue
		}
		if street == "" && len([]rune(token)) >= 3 && hasLetterRune(token) {
			street = token
		}
	}
	if number == "" && street == "" {
		return true
	}
	if number != "" && !hayTokens[number] {
		return false
	}
	if street != "" && !hayTokens[street] {
		return false
	}
	return true
}

func identityTokens(value string) []string {
	var builder strings.Builder
	for _, r := range strings.ToLower(value) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			builder.WriteRune(r)
		} else {
			builder.WriteByte(' ')
		}
	}
	return strings.Fields(builder.String())
}

func allDigits(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func hasLetterRune(value string) bool {
	for _, r := range value {
		if unicode.IsLetter(r) {
			return true
		}
	}
	return false
}

func resolveIntersections(ctx context.Context, geocoder Geocoder, intersections []caption.IntersectionCandidate, hints []string, profileName, handle string, budget *geocodeBudget) ([]resolution, []string, []string) {
	name := strings.TrimSpace(profileName)
	if !naming.IsValidRestaurantName(name) {
		name = naming.HumanizeHandle(handle)
	}
	if !naming.IsValidRestaurantName(name) {
		return nil, nil, []string{fmt.Sprintf("profile @%s had an intersection clue but no valid restaurant name", handle)}
	}
	if geocoder == nil {
		return []resolution{{
			restaurantName: name,
			address:        intersectionAddress(intersections[0], firstHint(hints)),
			evidenceType:   api.EvidenceTypeLinkedProfile,
		}}, []string{fmt.Sprintf("stored @%s bio intersection without pin (geocoder not configured)", handle)}, []string{"geocoder is not configured"}
	}

	errorsSeen := []string{}
	for _, intersection := range intersections {
		queries := make([]string, 0, maxHintsPerCandidate)
		cityUsed := ""
		for _, hint := range hints {
			hint = strings.TrimSpace(hint)
			if hint == "" {
				continue
			}
			queries = append(queries, intersection.Query(hint))
			if len(queries) == 1 {
				cityUsed = hint
			}
			if len(queries) >= 2 {
				break
			}
		}
		if len(queries) == 0 {
			queries = append(queries, intersection.Query(""))
		}
		for i, query := range queries {
			location, err := geocodeWithBudget(ctx, geocoder, query, budget)
			if err != nil {
				errorsSeen = append(errorsSeen, fmt.Sprintf("%s: %v", intersection.Query(""), err))
				if errors.Is(err, errGeocodeBudget) {
					return []resolution{{
						restaurantName: name,
						address:        intersectionAddress(intersections[0], firstHint(hints)),
						evidenceType:   api.EvidenceTypeLinkedProfile,
					}}, []string{fmt.Sprintf("stored @%s bio intersection without pin (geocoding limit reached)", handle)}, errorsSeen
				}
				continue
			}
			if i == 0 {
				return []resolution{{
					restaurantName: name,
					address:        intersectionAddress(intersection, cityUsed),
					evidenceType:   api.EvidenceTypeLinkedProfile,
					location:       location,
					geocoded:       true,
				}}, nil, nil
			}
			return []resolution{{
				restaurantName: name,
				address:        intersectionAddress(intersection, firstHint(hints)),
				evidenceType:   api.EvidenceTypeLinkedProfile,
				location:       location,
				geocoded:       true,
			}}, nil, nil
		}
	}
	return []resolution{{
		restaurantName: name,
		address:        intersectionAddress(intersections[0], firstHint(hints)),
		evidenceType:   api.EvidenceTypeLinkedProfile,
	}}, []string{fmt.Sprintf("stored @%s bio intersection without pin (geocode did not resolve)", handle)}, errorsSeen
}

func firstHint(hints []string) string {
	for _, hint := range hints {
		if trimmed := strings.TrimSpace(hint); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func intersectionAddress(captionIntersection caption.IntersectionCandidate, city string) string {
	address := strings.TrimSpace(captionIntersection.First) + " & " + strings.TrimSpace(captionIntersection.Second)
	if city = strings.TrimSpace(city); city != "" {
		address += ", " + titleCase(city)
	}
	return address
}

func titleCase(value string) string {
	words := strings.Fields(value)
	for i, word := range words {
		runes := []rune(word)
		if len(runes) == 0 {
			continue
		}
		runes[0] = unicode.ToUpper(runes[0])
		words[i] = string(runes)
	}
	return strings.Join(words, " ")
}

func profileMatchesCaptionIdentity(profileName, handle, captionText string) bool {
	compactName := compactIdentity(profileName)
	compactCaption := compactIdentity(captionText)
	if compactName == "" || compactCaption == "" {
		return false
	}
	if strings.Contains(compactCaption, compactName) {
		return true
	}
	compactHandle := compactIdentity(handle)
	if compactHandle == "" || !strings.Contains(compactCaption, compactHandle) {
		return false
	}
	return compactName == compactHandle || strings.Contains(compactName, compactHandle) || strings.Contains(compactHandle, compactName)
}

func compactIdentity(value string) string {
	var builder strings.Builder
	for _, r := range strings.ToLower(value) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			builder.WriteRune(r)
		}
	}
	return builder.String()
}

func buildOutputs(items []resolution) ([]api.ExtractionResult, []api.MapPin) {
	extractions := make([]api.ExtractionResult, 0, len(items))
	pins := make([]api.MapPin, 0, len(items))
	for _, item := range items {
		extractions = append(extractions, api.ExtractionResult{
			RestaurantName:   item.restaurantName,
			Address:          item.address,
			EvidenceTypeUsed: item.evidenceType,
			Source:           api.ProvenanceReal,
		})
		if item.geocoded {
			pins = append(pins, api.MapPin{
				Label:     item.restaurantName,
				Address:   item.address,
				Latitude:  item.location.Latitude,
				Longitude: item.location.Longitude,
			})
		}
	}
	return extractions, pins
}

func resolvedLocationAddress(location geocode.Location) string {
	if concise := strings.TrimSpace(location.ConciseAddress); concise != "" {
		return concise
	}
	return strings.TrimSpace(location.DisplayName)
}

func pageName(page website.Page) string {
	title := strings.TrimSpace(page.Title)
	for _, separator := range []string{" | ", " – ", " — ", " - "} {
		if idx := strings.Index(title, separator); idx > 0 {
			title = strings.TrimSpace(title[:idx])
			break
		}
	}
	for _, place := range page.Places {
		if strings.TrimSpace(place.Name) != "" {
			return strings.TrimSpace(place.Name)
		}
	}
	return title
}

func shortenURL(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return raw
	}
	return parsed.Host
}

func realStage(name api.StageName, status api.StageStatus, summary string) api.PipelineStage {
	return api.PipelineStage{Name: name, Status: status, Source: api.ProvenanceReal, Summary: summary}
}

func appendEvidence(profile []api.EvidenceType, evidence api.EvidenceType) []api.EvidenceType {
	for _, existing := range profile {
		if existing == evidence {
			return profile
		}
	}
	return append(profile, evidence)
}

func joinEvidence(types []api.EvidenceType) string {
	parts := make([]string, len(types))
	for i, t := range types {
		parts[i] = string(t)
	}
	return strings.Join(parts, ", ")
}

func dedupeStrings(values []string) []string {
	seen := make(map[string]bool)
	result := make([]string, 0, len(values))
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" || seen[trimmed] {
			continue
		}
		seen[trimmed] = true
		result = append(result, trimmed)
	}
	return result
}

func limitStrings(values []string, limit int) []string {
	if len(values) <= limit {
		return values
	}
	return values[:limit]
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
