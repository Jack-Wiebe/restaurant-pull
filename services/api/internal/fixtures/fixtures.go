// Package fixtures loads and validates the bundled deterministic fixture scenarios.
package fixtures

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/api"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/pipeline"
)

// Catalog is an immutable, validated set of fixtures and their media paths.
type Catalog struct {
	fixtures []api.Fixture
	byID     map[string]api.Fixture
	media    map[string]map[string]string
}

// Load reads scenarios/*.json under root and validates each fixture plus its media.
func Load(root string) (*Catalog, error) {
	scenarioDir := filepath.Join(root, "scenarios")
	entries, err := os.ReadDir(scenarioDir)
	if err != nil {
		return nil, fmt.Errorf("read fixture scenarios: %w", err)
	}

	files := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		files = append(files, entry.Name())
	}
	sort.Strings(files)
	if len(files) == 0 {
		return nil, fmt.Errorf("no fixture scenario JSON files found in %s", scenarioDir)
	}

	catalog := &Catalog{
		byID:  make(map[string]api.Fixture, len(files)),
		media: make(map[string]map[string]string, len(files)),
	}

	for _, name := range files {
		path := filepath.Join(scenarioDir, name)
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read fixture %s: %w", name, err)
		}

		var fx api.Fixture
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&fx); err != nil {
			return nil, fmt.Errorf("decode fixture %s: %w", name, err)
		}
		if err := ensureEOF(decoder); err != nil {
			return nil, fmt.Errorf("decode fixture %s: %w", name, err)
		}

		expectedID := strings.TrimSuffix(name, ".json")
		if fx.Id == "" {
			return nil, fmt.Errorf("fixture %s: id is required", name)
		}
		if fx.Id != expectedID {
			return nil, fmt.Errorf("fixture %s: id %q does not match filename", name, fx.Id)
		}
		if _, exists := catalog.byID[fx.Id]; exists {
			return nil, fmt.Errorf("duplicate fixture id %q", fx.Id)
		}

		mediaPaths, err := validateFixture(root, fx)
		if err != nil {
			return nil, fmt.Errorf("fixture %s: %w", fx.Id, err)
		}

		catalog.fixtures = append(catalog.fixtures, fx)
		catalog.byID[fx.Id] = fx
		catalog.media[fx.Id] = mediaPaths
	}

	return catalog, nil
}

// List returns the fixtures ordered by filename/id.
func (c *Catalog) List() []api.Fixture {
	return append([]api.Fixture(nil), c.fixtures...)
}

// Get finds a fixture by id.
func (c *Catalog) Get(id string) (api.Fixture, bool) {
	fx, ok := c.byID[id]
	return fx, ok
}

// MediaPath returns the on-disk path for a fixture media asset.
func (c *Catalog) MediaPath(fixtureID, assetID string) (string, bool) {
	assets, ok := c.media[fixtureID]
	if !ok {
		return "", false
	}
	path, ok := assets[assetID]
	return path, ok
}

func ensureEOF(decoder *json.Decoder) error {
	var extra any
	err := decoder.Decode(&extra)
	if err == io.EOF {
		return nil
	}
	if err == nil {
		return fmt.Errorf("unexpected trailing JSON content")
	}
	return err
}

func validateFixture(root string, fx api.Fixture) (map[string]string, error) {
	if !isSafeSegment(fx.Id) {
		return nil, fmt.Errorf("id must be a safe single path segment")
	}
	if strings.TrimSpace(fx.Title) == "" {
		return nil, fmt.Errorf("title is required")
	}
	if strings.TrimSpace(fx.Description) == "" {
		return nil, fmt.Errorf("description is required")
	}

	if len(pipeline.PayloadTypes(fx.Payload)) == 0 {
		return nil, fmt.Errorf("payload must include a URL, non-empty text, or media")
	}
	if len(fx.PayloadTypes) == 0 {
		return nil, fmt.Errorf("payloadTypes must not be empty")
	}
	for _, pt := range fx.PayloadTypes {
		if !pt.Valid() {
			return nil, fmt.Errorf("unknown payload type %q", pt)
		}
	}
	computedTypes := pipeline.PayloadTypes(fx.Payload)
	if !reflect.DeepEqual(fx.PayloadTypes, computedTypes) {
		return nil, fmt.Errorf("payloadTypes %v do not match payload content %v", fx.PayloadTypes, computedTypes)
	}

	if len(fx.EvidenceProfile) == 0 {
		return nil, fmt.Errorf("evidenceProfile must not be empty")
	}
	profile := make(map[api.EvidenceType]bool, len(fx.EvidenceProfile))
	for _, ev := range fx.EvidenceProfile {
		if !ev.Valid() {
			return nil, fmt.Errorf("unknown evidence type %q", ev)
		}
		if profile[ev] {
			return nil, fmt.Errorf("duplicate evidence type %q", ev)
		}
		profile[ev] = true
	}

	mediaPaths := make(map[string]string, len(fx.Media))
	for _, asset := range fx.Media {
		if !isSafeSegment(asset.AssetId) {
			return nil, fmt.Errorf("asset id %q must be a safe single path segment", asset.AssetId)
		}
		if _, exists := mediaPaths[asset.AssetId]; exists {
			return nil, fmt.Errorf("duplicate asset id %q", asset.AssetId)
		}
		if !asset.Kind.Valid() {
			return nil, fmt.Errorf("asset %q has unknown kind %q", asset.AssetId, asset.Kind)
		}
		wantURL := fmt.Sprintf("/v1/fixtures/%s/media/%s", fx.Id, asset.AssetId)
		if asset.Url != wantURL {
			return nil, fmt.Errorf("asset %q url = %q, want %q", asset.AssetId, asset.Url, wantURL)
		}
		if strings.TrimSpace(asset.Label) == "" {
			return nil, fmt.Errorf("asset %q label is required", asset.AssetId)
		}
		path := filepath.Join(root, "assets", fx.Id, asset.AssetId)
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			return nil, fmt.Errorf("asset %q file is missing at %s", asset.AssetId, path)
		}
		mediaPaths[asset.AssetId] = path
	}

	if fx.Payload.Media != nil {
		for _, ref := range *fx.Payload.Media {
			if !ref.Kind.Valid() {
				return nil, fmt.Errorf("payload media reference has unknown kind %q", ref.Kind)
			}
			asset, ok := mediaByID(fx.Media, ref.FixtureAssetId)
			if !ok {
				return nil, fmt.Errorf("payload media reference %q is not declared in media", ref.FixtureAssetId)
			}
			if asset.Kind != ref.Kind {
				return nil, fmt.Errorf("payload media reference %q kind %q does not match asset kind %q", ref.FixtureAssetId, ref.Kind, asset.Kind)
			}
		}
	}

	for _, item := range fx.EvidenceItems {
		if !item.Type.Valid() {
			return nil, fmt.Errorf("evidence item has unknown evidence type %q", item.Type)
		}
		if !profile[item.Type] {
			return nil, fmt.Errorf("evidence item type %q is not in evidenceProfile", item.Type)
		}
		if strings.TrimSpace(item.Summary) == "" {
			return nil, fmt.Errorf("evidence item %q needs a summary", item.Type)
		}
		if item.FixtureAssetId != nil {
			asset, ok := mediaByID(fx.Media, *item.FixtureAssetId)
			if !ok {
				return nil, fmt.Errorf("evidence item references unknown asset %q", *item.FixtureAssetId)
			}
			if (item.Type == api.EvidenceTypeImage && asset.Kind != api.MediaKindImage) ||
				(item.Type == api.EvidenceTypeAudio && asset.Kind != api.MediaKindAudio) {
				return nil, fmt.Errorf("evidence item %q references asset with incompatible kind %q", item.Type, asset.Kind)
			}
		}
	}

	if len(fx.ExpectedExtractions) == 0 {
		return nil, fmt.Errorf("expectedExtractions must not be empty")
	}
	if len(fx.ExpectedPins) != len(fx.ExpectedExtractions) {
		return nil, fmt.Errorf("expectedPins count %d must match expectedExtractions count %d", len(fx.ExpectedPins), len(fx.ExpectedExtractions))
	}
	for i, extraction := range fx.ExpectedExtractions {
		if strings.TrimSpace(extraction.RestaurantName) == "" || strings.TrimSpace(extraction.Address) == "" {
			return nil, fmt.Errorf("expectedExtractions[%d] needs restaurantName and address", i)
		}
		if !extraction.EvidenceTypeUsed.Valid() || !profile[extraction.EvidenceTypeUsed] {
			return nil, fmt.Errorf("expectedExtractions[%d] evidenceTypeUsed %q is not in evidenceProfile", i, extraction.EvidenceTypeUsed)
		}
		if extraction.Source != api.ProvenanceMock {
			return nil, fmt.Errorf("expectedExtractions[%d] source must be mock", i)
		}
		pin := fx.ExpectedPins[i]
		if strings.TrimSpace(pin.Label) == "" || strings.TrimSpace(pin.Address) == "" {
			return nil, fmt.Errorf("expectedPins[%d] needs label and address", i)
		}
		if pin.Label != extraction.RestaurantName || pin.Address != extraction.Address {
			return nil, fmt.Errorf("expectedPins[%d] label/address must match expectedExtractions[%d]", i, i)
		}
		if pin.Latitude < -90 || pin.Latitude > 90 || pin.Longitude < -180 || pin.Longitude > 180 {
			return nil, fmt.Errorf("expectedPins[%d] coordinates out of range", i)
		}
		if pin.Latitude == 0 && pin.Longitude == 0 {
			return nil, fmt.Errorf("expectedPins[%d] coordinates must not both be zero", i)
		}
	}

	return mediaPaths, nil
}

func isSafeSegment(value string) bool {
	if value == "" || value == "." || value == ".." {
		return false
	}
	return !strings.ContainsAny(value, `/\`)
}

// MediaByID is a small helper kept here to avoid repeating linear scans.
func mediaByID(media []api.FixtureMedia, assetID string) (api.FixtureMedia, bool) {
	for _, asset := range media {
		if asset.AssetId == assetID {
			return asset, true
		}
	}
	return api.FixtureMedia{}, false
}
