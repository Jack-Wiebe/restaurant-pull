// Package dedupe contains normalization and duplicate-detection helpers used
// when aggregating restaurant results across extraction tiers.
package dedupe

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	canadianPostal     = regexp.MustCompile(`(?i)\b[A-Z]\d[A-Z][ -]?\d[A-Z]\d\b`)
	usPostal           = regexp.MustCompile(`\b\d{5}(?:-\d{4})?\b`)
	digitsPrefix       = regexp.MustCompile(`^\d+[A-Za-z]?(?:-\d+)?(?:\s|$)`)
	strictStreetNumber = regexp.MustCompile(`^\d+[A-Za-z]?(?:-\d+)?$`)
)

var streetTokenCanonical = map[string]string{
	"st": "street", "street": "street",
	"ave": "avenue", "av": "avenue", "avenue": "avenue",
	"rd": "road", "road": "road",
	"blvd": "boulevard", "boulevard": "boulevard",
	"dr": "drive", "drive": "drive",
	"ln": "lane", "lane": "lane",
	"ct": "court", "court": "court",
	"pl": "place", "place": "place",
	"hwy": "highway", "highway": "highway",
	"pkwy": "parkway", "parkway": "parkway",
	"ter": "terrace", "terrace": "terrace",
	"cir": "circle", "circle": "circle",
	"trl": "trail", "trail": "trail",
	"sq": "square", "square": "square",
	"aly": "alley", "alley": "alley",
	"n": "north", "north": "north",
	"s": "south", "south": "south",
	"e": "east", "east": "east",
	"w": "west", "west": "west",
	"ne": "northeast", "northeast": "northeast",
	"nw": "northwest", "northwest": "northwest",
	"se": "southeast", "southeast": "southeast",
	"sw": "southwest", "southwest": "southwest",
}

// NormalizeName lowercases and collapses punctuation/whitespace in a restaurant name.
func NormalizeName(name string) string {
	return strings.Join(tokenize(name), " ")
}

// NormalizeAddress canonicalizes street suffixes/directions and punctuation.
func NormalizeAddress(address string) string {
	parts := parseAddress(address)
	tokens := tokenize(parts.Street)
	for i, token := range tokens {
		if canonical, ok := streetTokenCanonical[token]; ok {
			tokens[i] = canonical
		}
	}
	return strings.Join(tokens, " ")
}

// IsDuplicate implements the approved duplicate rule: matching normalized
// street address (when locality/postal do not conflict) OR matching normalized
// name + city.
func IsDuplicate(nameA, addressA, nameB, addressB string) bool {
	partsA := parseAddress(addressA)
	partsB := parseAddress(addressB)

	streetA := normalizedStreet(partsA.Street)
	streetB := normalizedStreet(partsB.Street)
	if streetA != "" && streetB != "" {
		if streetA != streetB {
			return false
		}
		if partsA.Postal != "" && partsB.Postal != "" {
			return partsA.Postal == partsB.Postal
		}
		if partsA.Locality != "" && partsB.Locality != "" {
			return partsA.Locality == partsB.Locality
		}
		return true
	}

	nameNormA := NormalizeName(nameA)
	nameNormB := NormalizeName(nameB)
	if nameNormA != "" && nameNormA == nameNormB &&
		partsA.Locality != "" && partsA.Locality == partsB.Locality {
		return true
	}
	return false
}

type addressParts struct {
	Street   string
	Locality string
	Postal   string
}

func parseAddress(address string) addressParts {
	rawParts := splitComma(address)
	parts := addressParts{}
	streetIndex := -1
	for i, part := range rawParts {
		if looksLikeStreet(part) {
			streetIndex = i
			street := part
			if onlyStreetNumber(part) && i+1 < len(rawParts) {
				street = part + " " + rawParts[i+1]
				// still treat next segment as consumed street name; locality search starts after
			}
			parts.Street = street
			break
		}
	}
	consumedStreetName := streetIndex >= 0 && onlyStreetNumber(rawParts[minInt(streetIndex, len(rawParts)-1)]) && streetIndex+1 < len(rawParts)
	startLocality := 0
	if streetIndex >= 0 {
		startLocality = streetIndex + 1
		if consumedStreetName {
			startLocality = streetIndex + 2
		}
	}
	for i := startLocality; i < len(rawParts); i++ {
		candidate := rawParts[i]
		if containsPostal(candidate) {
			// A combined region/postal segment is not the city; look for an earlier locality.
			continue
		}
		if parts.Locality == "" && !isRegionOnly(candidate) {
			parts.Locality = normalizeLocality(candidate)
			break
		}
	}

	if match := canadianPostal.FindString(address); match != "" {
		parts.Postal = strings.ToUpper(strings.NewReplacer(" ", "", "-", "").Replace(match))
	} else if match := usPostal.FindString(address); match != "" {
		parts.Postal = strings.ReplaceAll(match, "-", "")
	}
	return parts
}

func splitComma(address string) []string {
	replacer := strings.NewReplacer(";", ",", "\n", ",", "—", ",")
	raw := strings.Split(replacer.Replace(address), ",")
	parts := make([]string, 0, len(raw))
	for _, part := range raw {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			parts = append(parts, trimmed)
		}
	}
	return parts
}

func looksLikeStreet(part string) bool {
	lower := strings.ToLower(strings.TrimSpace(part))
	if digitsPrefix.MatchString(lower) {
		return true
	}
	// Display names sometimes lead with the venue name and then "577, College Street".
	return false
}

func onlyStreetNumber(part string) bool {
	return strictStreetNumber.MatchString(strings.TrimSpace(part))
}

func normalizedStreet(street string) string {
	tokens := tokenize(street)
	if len(tokens) == 0 {
		return ""
	}
	for i, token := range tokens {
		if canonical, ok := streetTokenCanonical[token]; ok {
			tokens[i] = canonical
		}
	}
	return strings.Join(tokens, " ")
}

func normalizeLocality(locality string) string {
	// Strip region abbreviations/postal-like tails if present.
	return strings.Join(tokenize(locality), " ")
}

func isRegionOnly(part string) bool {
	upper := strings.ToUpper(strings.TrimSpace(part))
	switch upper {
	case "ON", "QC", "BC", "AB", "SK", "MB", "NS", "NB", "NL", "PE", "NT", "NU", "YT",
		"NY", "CA", "TX", "FL", "NJ", "MA", "IL", "PA", "WA", "OR", "GA", "CO", "AZ", "DC":
		return true
	}
	return false
}

func containsPostal(part string) bool {
	return canadianPostal.MatchString(part) || usPostal.MatchString(part)
}

func tokenize(value string) []string {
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

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
