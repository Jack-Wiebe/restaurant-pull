// Package realflow orchestrates the Real Share pipeline: caption fetch,
// deterministic caption-address extraction, linked-profile fallbacks, and
// Nominatim geocoding.
package realflow

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/api"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/caption"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/geocode"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/instagram"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/website"
)

// Fetcher retrieves a caption for a public Instagram post/reel URL.
type Fetcher interface {
	FetchCaption(ctx context.Context, rawURL string) (string, error)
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

type resolution struct {
	restaurantName string
	address        string
	evidenceType   api.EvidenceType
	location       geocode.Location
}

type candidateOption struct {
	candidate caption.AddressCandidate
	name      string
}

const maxGeocodeAttemptsPerTier = 3

// Run executes the real-share pipeline. Validation and caption-fetch failures
// are returned as errors; extraction/geocoding/lookup failures are represented
// in the returned Output with status failed so the caller can persist a trace.
func Run(ctx context.Context, input Input, deps Deps) (Output, error) {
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
		if deps.Fetcher == nil {
			return Output{}, &FetchError{Message: "caption fetcher is not configured; paste the caption manually and retry"}
		}
		fetched, err := deps.Fetcher.FetchCaption(ctx, parsed.CanonicalURL)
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
	stages := make([]api.PipelineStage, 0, 10)
	stages = append(stages, realStage(api.Capture, api.StageStatusSucceeded, "Captured real share URL: "+canonicalURL))

	if manualCaption {
		stages = append(stages, realStage(api.FetchCaption, api.StageStatusSkipped, "Using manually provided caption; live fetch skipped"))
	} else {
		stages = append(stages, realStage(api.FetchCaption, api.StageStatusSucceeded, fmt.Sprintf("Fetched caption from Instagram embed (%d characters)", len([]rune(captionText)))))
	}

	handles := instagram.ExtractProfileHandles(captionText)
	captionWebsiteLinks := website.ExtractLinks(captionText)
	evidenceProfile := []api.EvidenceType{api.EvidenceTypeCaption}
	if len(handles) > 0 {
		evidenceProfile = appendEvidence(evidenceProfile, api.EvidenceTypeLinkedProfile)
	}
	if len(captionWebsiteLinks) > 0 {
		evidenceProfile = appendEvidence(evidenceProfile, api.EvidenceTypeWebsite)
	}
	stages = append(stages, realStage(api.ClassifyEvidence, api.StageStatusSucceeded, "Real evidence profile: "+joinEvidence(evidenceProfile)))

	extracted, captionErr := caption.Extract(captionText)
	if captionErr == nil {
		stages = append(stages, realStage(api.ExtractCandidate, api.StageStatusSucceeded, fmt.Sprintf("Real caption-address extraction: %s — %s", extracted.RestaurantName, extracted.Address)))
		stages = append(stages,
			realStage(api.FetchProfile, api.StageStatusSkipped, "Not needed; caption address resolved"),
			realStage(api.FetchWebsite, api.StageStatusSkipped, "Not needed; caption address resolved"),
			realStage(api.SearchNameCity, api.StageStatusSkipped, "Not needed; caption address resolved"),
		)
		return finishCaptionResolution(ctx, deps.Geocoder, resolvedPayload, evidenceProfile, stages, extracted), nil
	}

	stages = append(stages, realStage(api.ExtractCandidate, api.StageStatusFailed, "Caption-address extraction failed: "+captionErr.Error()+"; trying fallback tiers"))

	profileName := ""
	profileHintText := ""
	profileWebsiteLinks := []string{}

	// Tier 1: anonymous profile page/embed scan.
	profileStage := realStage(api.FetchProfile, api.StageStatusSkipped, "No @handle or profile link in caption")
	var tier1Resolution *resolution
	if len(handles) > 0 {
		if deps.ProfileFetcher == nil {
			profileStage = realStage(api.FetchProfile, api.StageStatusFailed, "Profile fetcher is not configured")
		} else {
			profileStage, tier1Resolution, profileName, profileHintText, profileWebsiteLinks = runProfileTier(ctx, deps, handles, captionText)
		}
	}
	if tier1Resolution != nil {
		profileStage.Status = api.StageStatusSucceeded
		profileStage.Summary = fmt.Sprintf("Resolved from linked profile (%s): %s — %s", tier1Resolution.evidenceType, tier1Resolution.restaurantName, tier1Resolution.address)
	}
	stages = append(stages, profileStage)
	if tier1Resolution != nil {
		stages = append(stages,
			realStage(api.FetchWebsite, api.StageStatusSkipped, "Not needed; profile resolution succeeded"),
			realStage(api.SearchNameCity, api.StageStatusSkipped, "Not needed; profile resolution succeeded"),
		)
		return finishResolved(resolvedPayload, evidenceProfile, stages, *tier1Resolution), nil
	}

	// Tier 2: external website scrape from profile bio/header and caption links.
	links := dedupeStrings(append(append([]string{}, captionWebsiteLinks...), profileWebsiteLinks...))
	websiteStage := realStage(api.FetchWebsite, api.StageStatusSkipped, "No external website link found in caption or profile")
	var tier2Resolution *resolution
	websiteName := ""
	if len(links) > 0 {
		websiteStage, tier2Resolution, websiteName = runWebsiteTier(ctx, deps, links, captionText, profileName)
	}
	stages = append(stages, websiteStage)
	if tier2Resolution != nil {
		evidenceProfile = appendEvidence(evidenceProfile, api.EvidenceTypeWebsite)
		stages = append(stages, realStage(api.SearchNameCity, api.StageStatusSkipped, "Not needed; website resolution succeeded"))
		return finishResolved(resolvedPayload, evidenceProfile, stages, *tier2Resolution), nil
	}

	// Tier 3: name/city search accepting the top Nominatim result.
	searchStage := realStage(api.SearchNameCity, api.StageStatusSkipped, "No restaurant name candidate available for city search")
	var tier3Resolution *resolution
	if deps.Geocoder != nil {
		var names []string
		names = append(names, nonEmpty(profileName, websiteName, caption.ExtractNameFromText(captionText))...)
		for _, handle := range handles {
			names = append(names, humanizeHandle(handle))
		}
		names = dedupeStrings(names)
		hints := caption.CityHints(captionText, profileName, profileHintText)
		if len(names) > 0 {
			var err error
			tier3Resolution, err = runNameCitySearch(ctx, deps.Geocoder, names, hints)
			if tier3Resolution != nil {
				evidenceProfile = appendEvidence(evidenceProfile, api.EvidenceTypeNameCitySearch)
				searchStage = realStage(api.SearchNameCity, api.StageStatusSucceeded, fmt.Sprintf("Top result from name/city search: %s — %s", tier3Resolution.restaurantName, tier3Resolution.address))
			} else {
				searchStage = realStage(api.SearchNameCity, api.StageStatusFailed, "Name/city search found no result: "+err.Error())
			}
		} else {
			searchStage = realStage(api.SearchNameCity, api.StageStatusSkipped, "No restaurant name candidate available for city search")
		}
	} else {
		searchStage = realStage(api.SearchNameCity, api.StageStatusFailed, "Geocoder is not configured for name/city search")
	}
	stages = append(stages, searchStage)
	if tier3Resolution != nil {
		return finishResolved(resolvedPayload, evidenceProfile, stages, *tier3Resolution), nil
	}

	// All tiers exhausted.
	stages = append(stages,
		realStage(api.ResolveRestaurant, api.StageStatusFailed, "No fallback tier produced a restaurant and address"),
		realStage(api.Geocode, api.StageStatusSkipped, "Skipped because no address candidate resolved"),
		realStage(api.CreatePin, api.StageStatusSkipped, "Skipped because no address candidate resolved"),
	)
	return Output{
		Payload:         resolvedPayload,
		EvidenceProfile: evidenceProfile,
		Status:          api.SubmissionStatusFailed,
		Stages:          stages,
		Mode:            api.SubmissionModeReal,
	}, nil
}

func finishCaptionResolution(ctx context.Context, geocoder Geocoder, payload api.SharePayload, evidenceProfile []api.EvidenceType, stages []api.PipelineStage, extracted caption.Result) Output {
	extraction := &api.ExtractionResult{
		RestaurantName:   extracted.RestaurantName,
		Address:          extracted.Address,
		EvidenceTypeUsed: api.EvidenceTypeCaption,
		Source:           api.ProvenanceReal,
	}
	if geocoder == nil {
		stages = append(stages,
			realStage(api.ResolveRestaurant, api.StageStatusSucceeded, fmt.Sprintf("Resolved restaurant candidate from caption rules: %s — %s", extracted.RestaurantName, extracted.Address)),
			realStage(api.Geocode, api.StageStatusFailed, "Geocoding failed: geocoder is not configured"),
			realStage(api.CreatePin, api.StageStatusSkipped, "Skipped because geocoding failed"),
		)
		return Output{Payload: payload, EvidenceProfile: evidenceProfile, Status: api.SubmissionStatusFailed, Stages: stages, Extraction: extraction, Mode: api.SubmissionModeReal}
	}
	location, err := geocoder.Geocode(ctx, extracted.Address)
	if err != nil {
		stages = append(stages,
			realStage(api.ResolveRestaurant, api.StageStatusSucceeded, fmt.Sprintf("Resolved restaurant candidate from caption rules: %s — %s", extracted.RestaurantName, extracted.Address)),
			realStage(api.Geocode, api.StageStatusFailed, "Geocoding failed: "+err.Error()),
			realStage(api.CreatePin, api.StageStatusSkipped, "Skipped because geocoding failed"),
		)
		return Output{Payload: payload, EvidenceProfile: evidenceProfile, Status: api.SubmissionStatusFailed, Stages: stages, Extraction: extraction, Mode: api.SubmissionModeReal}
	}
	return finishResolved(payload, evidenceProfile, stages, resolution{
		restaurantName: extracted.RestaurantName,
		address:        extracted.Address,
		evidenceType:   api.EvidenceTypeCaption,
		location:       location,
	})
}

func finishResolved(payload api.SharePayload, evidenceProfile []api.EvidenceType, stages []api.PipelineStage, resolved resolution) Output {
	extraction := &api.ExtractionResult{
		RestaurantName:   resolved.restaurantName,
		Address:          resolved.address,
		EvidenceTypeUsed: resolved.evidenceType,
		Source:           api.ProvenanceReal,
	}
	stages = append(stages,
		realStage(api.ResolveRestaurant, api.StageStatusSucceeded, fmt.Sprintf("Resolved restaurant via %s: %s — %s", resolved.evidenceType, resolved.restaurantName, resolved.address)),
		realStage(api.Geocode, api.StageStatusSucceeded, fmt.Sprintf("Geocoded via OpenStreetMap: %.6f, %.6f", resolved.location.Latitude, resolved.location.Longitude)),
		realStage(api.CreatePin, api.StageStatusSucceeded, "Pin created: "+resolved.restaurantName),
	)
	pin := &api.MapPin{
		Label:     resolved.restaurantName,
		Address:   resolved.address,
		Latitude:  resolved.location.Latitude,
		Longitude: resolved.location.Longitude,
	}
	return Output{
		Payload:         payload,
		EvidenceProfile: evidenceProfile,
		Status:          api.SubmissionStatusResolved,
		Stages:          stages,
		Extraction:      extraction,
		Pin:             pin,
		Mode:            api.SubmissionModeReal,
	}
}

func runProfileTier(ctx context.Context, deps Deps, handles []string, captionText string) (api.PipelineStage, *resolution, string, string, []string) {
	var errorsSeen []string
	var websiteLinks []string
	var nameSeen string
	var hintParts []string
	stage := realStage(api.FetchProfile, api.StageStatusFailed, "")

	for _, handle := range handles {
		if len(handle) == 0 {
			continue
		}
		profile, err := deps.ProfileFetcher.FetchProfile(ctx, handle)
		if err != nil {
			errorsSeen = append(errorsSeen, err.Error())
			continue
		}
		if profile.FullName != "" {
			nameSeen = firstNonEmpty(nameSeen, profile.FullName)
		}
		websiteLinks = append(websiteLinks, profile.WebsiteLinks...)

		profileTexts := []string{}
		if strings.TrimSpace(profile.Bio) != "" {
			profileTexts = append(profileTexts, profile.Bio)
		}
		if strings.TrimSpace(profile.MetaDescription) != "" {
			profileTexts = append(profileTexts, profile.MetaDescription)
		}
		lowerHandle := strings.ToLower(handle)
		lowerName := strings.ToLower(profile.FullName)
		matchedCaptions := []string{}
		for _, postCaption := range profile.PostCaptions {
			lowerCaption := strings.ToLower(postCaption)
			if strings.Contains(lowerCaption, "@"+lowerHandle) || strings.Contains(lowerCaption, lowerHandle) ||
				(lowerName != "" && strings.Contains(lowerCaption, lowerName)) {
				matchedCaptions = append(matchedCaptions, postCaption)
			}
		}
		allProfileTexts := append([]string{}, profileTexts...)
		allProfileTexts = append(allProfileTexts, matchedCaptions...)
		hintParts = append(hintParts, allProfileTexts...)
		candidates := collectCandidates(allProfileTexts, profile.FullName, captionText)
		if len(candidates) == 0 {
			errorsSeen = append(errorsSeen, fmt.Sprintf("profile @%s had no address clues", handle))
			continue
		}
		hints := caption.CityHints(append([]string{captionText}, allProfileTexts...)...)
		resolved, _, lastErr := tryCandidates(ctx, deps.Geocoder, candidates, hints, api.EvidenceTypeLinkedProfile)
		if resolved != nil {
			if resolved.restaurantName == "" {
				resolved.restaurantName = firstNonEmpty(profile.FullName, humanizeHandle(handle))
			}
			return stage, resolved, nameSeen, strings.Join(hintParts, "\n"), websiteLinks
		}
		errorsSeen = append(errorsSeen, fmt.Sprintf("profile @%s address clue could not be geocoded: %v", handle, lastErr))
	}

	if len(errorsSeen) == 0 {
		errorsSeen = append(errorsSeen, "no profile information found")
	}
	stage.Summary = "Profile lookup did not resolve an address: " + strings.Join(errorsSeen, "; ")
	return stage, nil, nameSeen, strings.Join(hintParts, "\n"), websiteLinks
}

func runWebsiteTier(ctx context.Context, deps Deps, links []string, captionText, profileName string) (api.PipelineStage, *resolution, string) {
	stage := realStage(api.FetchWebsite, api.StageStatusFailed, "")
	if deps.WebsiteFetcher == nil {
		stage.Summary = "Website fetcher is not configured"
		return stage, nil, ""
	}
	var errorsSeen []string
	nameSeen := ""
	tried := 0
	for _, link := range links {
		if tried >= 2 {
			break
		}
		tried++
		page, err := deps.WebsiteFetcher.FetchPage(ctx, link)
		if err != nil {
			errorsSeen = append(errorsSeen, fmt.Sprintf("%s: %v", shortenURL(link), err))
			continue
		}
		candidates := collectPageCandidates(page, profileName)
		if len(candidates) == 0 {
			errorsSeen = append(errorsSeen, fmt.Sprintf("%s had no address clues", shortenURL(link)))
			continue
		}
		if nameSeen == "" {
			nameSeen = firstNonEmpty(pageName(page), profileName)
		}
		hints := caption.CityHints(captionText, page.Title, page.Description, page.Text)
		resolved, _, lastErr := tryCandidates(ctx, deps.Geocoder, candidates, hints, api.EvidenceTypeWebsite)
		if resolved != nil {
			name := firstNonEmpty(resolved.restaurantName, pageName(page), profileName, caption.ExtractNameFromText(page.Text))
			if name == "" {
				name = firstDisplayName(resolved.address)
			}
			resolved.restaurantName = name
			stage.Status = api.StageStatusSucceeded
			stage.Summary = fmt.Sprintf("Resolved from website %s: %s — %s", shortenURL(link), resolved.restaurantName, resolved.address)
			return stage, resolved, name
		}
		errorsSeen = append(errorsSeen, fmt.Sprintf("%s address clue could not be geocoded: %v", shortenURL(link), lastErr))
	}
	if len(errorsSeen) == 0 {
		errorsSeen = append(errorsSeen, "no website links could be processed")
	}
	stage.Summary = "Website scrape did not resolve an address: " + strings.Join(errorsSeen, "; ")
	return stage, nil, nameSeen
}

func runNameCitySearch(ctx context.Context, geocoder Geocoder, names, hints []string) (*resolution, error) {
	queries := make([]string, 0, 3)
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		if len(hints) > 0 {
			for _, hint := range hints {
				if len(queries) >= maxGeocodeAttemptsPerTier {
					break
				}
				queries = append(queries, name+" "+hint)
			}
		} else if len(queries) < maxGeocodeAttemptsPerTier {
			queries = append(queries, name)
		}
		if len(queries) >= maxGeocodeAttemptsPerTier {
			break
		}
	}
	if len(queries) == 0 {
		return nil, errors.New("no name/city query candidates")
	}
	var lastErr error
	for _, query := range queries {
		location, err := geocoder.Geocode(ctx, query)
		if err != nil {
			lastErr = err
			continue
		}
		name := firstNonEmpty(strings.TrimSpace(names[0]), firstDisplayName(location.DisplayName))
		address := resolvedLocationAddress(location)
		if address == "" {
			address = query
		}
		return &resolution{
			restaurantName: name,
			address:        address,
			evidenceType:   api.EvidenceTypeNameCitySearch,
			location:       location,
		}, nil
	}
	if lastErr == nil {
		lastErr = errors.New("no geocoding result")
	}
	return nil, lastErr
}

func collectCandidates(texts []string, name string, captionText string) []candidateOption {
	seen := make(map[string]bool)
	candidates := make([]candidateOption, 0, 4)
	for _, text := range texts {
		for _, candidate := range caption.FindAddressCandidates(text) {
			key := strings.ToLower(candidate.Address)
			if seen[key] {
				continue
			}
			seen[key] = true
			candidateName := name
			if candidateName == "" {
				candidateName = caption.ExtractNameFromText(text)
			}
			if candidateName == "" {
				candidateName = caption.ExtractNameFromText(captionText)
			}
			candidates = append(candidates, candidateOption{candidate: candidate, name: candidateName})
		}
	}
	return candidates
}

func collectPageCandidates(page website.Page, profileName string) []candidateOption {
	seen := make(map[string]bool)
	candidates := make([]candidateOption, 0, 4)
	add := func(candidate caption.AddressCandidate, name string) {
		key := strings.ToLower(candidate.Address)
		if seen[key] || strings.TrimSpace(candidate.Address) == "" {
			return
		}
		seen[key] = true
		candidates = append(candidates, candidateOption{candidate: candidate, name: name})
	}

	for _, place := range page.Places {
		found := caption.FindAddressCandidates(place.Address)
		if len(found) == 0 {
			continue
		}
		name := firstNonEmpty(place.Name, profileName, pageName(page))
		for _, candidate := range found {
			add(candidate, name)
		}
	}
	pageText := strings.Join([]string{page.Title, page.Description, page.Text}, "\n")
	for _, candidate := range caption.FindAddressCandidates(pageText) {
		add(candidate, firstNonEmpty(profileName, pageName(page), caption.ExtractNameFromText(page.Text)))
	}
	return candidates
}

func tryCandidates(ctx context.Context, geocoder Geocoder, candidates []candidateOption, hints []string, evidenceType api.EvidenceType) (*resolution, int, error) {
	if geocoder == nil {
		return nil, 0, errors.New("geocoder is not configured")
	}
	var lastErr error
	calls := 0
	seenQueries := make(map[string]bool)
	for _, option := range candidates {
		queries := candidateQueries(option.candidate, hints)
		for _, query := range queries {
			if calls >= maxGeocodeAttemptsPerTier {
				return nil, calls, lastErr
			}
			if seenQueries[strings.ToLower(query)] {
				continue
			}
			seenQueries[strings.ToLower(query)] = true
			location, err := geocoder.Geocode(ctx, query)
			calls++
			if err != nil {
				lastErr = err
				continue
			}
			address := option.candidate.Address
			if !option.candidate.Complete {
				address = resolvedLocationAddress(location)
				if address == "" {
					address = option.candidate.Address
				}
			}
			name := strings.TrimSpace(option.name)
			if name == "" {
				name = firstDisplayName(address)
			}
			return &resolution{
				restaurantName: name,
				address:        address,
				evidenceType:   evidenceType,
				location:       location,
			}, calls, nil
		}
	}
	if lastErr == nil {
		lastErr = errors.New("no geocoding result")
	}
	return nil, calls, lastErr
}

func candidateQueries(candidate caption.AddressCandidate, hints []string) []string {
	if candidate.Complete {
		return []string{candidate.Address}
	}
	queries := make([]string, 0, 3)
	for _, hint := range hints {
		hint = strings.TrimSpace(hint)
		if hint == "" {
			continue
		}
		queries = append(queries, candidate.Address+" "+hint)
		if len(queries) >= maxGeocodeAttemptsPerTier {
			break
		}
	}
	if len(queries) == 0 {
		queries = append(queries, candidate.Address)
	}
	return queries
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

func resolvedLocationAddress(location geocode.Location) string {
	if concise := strings.TrimSpace(location.ConciseAddress); concise != "" {
		return concise
	}
	return strings.TrimSpace(location.DisplayName)
}

func firstDisplayName(address string) string {
	if idx := strings.Index(address, ","); idx > 0 {
		return strings.TrimSpace(address[:idx])
	}
	return strings.TrimSpace(address)
}

func humanizeHandle(handle string) string {
	handle = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(handle)), "@")
	return strings.ReplaceAll(handle, "_", " ")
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

func nonEmpty(values ...string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
