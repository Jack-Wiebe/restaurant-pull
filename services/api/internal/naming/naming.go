// Package naming contains restaurant-name validation and normalization helpers
// shared by caption, profile, and geocoder fallbacks.
package naming

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	genericNames = map[string]bool{
		"posts": true, "post": true, "instagram": true,
		"down chevron icon": true, "up chevron icon": true, "chevron icon": true,
		"followers": true, "follower": true, "following": true,
		"home": true, "explore": true, "reels": true, "search": true,
		"notifications": true, "notification": true, "messages": true, "message": true,
		"profile": true, "log in": true, "login": true, "sign up": true, "signup": true,
		"send message": true, "more": true, "see more": true, "view profile": true,
		"instagram photos and videos": true, "photos and videos": true,
		"loading": true, "error": true, "menu": true, "close": true, "back": true, "next": true,
	}

	genericCountPattern = regexp.MustCompile(`(?i)^\d[\d,.\s]*(posts?|followers?|following)$`)
	addressLikePattern  = regexp.MustCompile(`(?i)^\d+[A-Za-z]?(?:\s+|,\s*).*\b(street|st|road|rd|avenue|ave|boulevard|blvd|drive|dr|lane|ln|way|court|ct|place|pl|highway|hwy|parkway|pkwy|terrace|ter|circle|cir|trail|trl|square|sq|loop|alley|aly)\.?(?:\s+(north|south|east|west|n|s|e|w|ne|nw|se|sw))?$`)
	streetLikePattern   = regexp.MustCompile(`(?i)^.*\b(street|st|road|rd|avenue|ave|boulevard|blvd|drive|dr|lane|ln|way|court|ct|place|pl|highway|hwy|parkway|pkwy|terrace|ter|circle|cir|trail|trl|square|sq|loop|alley|aly)\.?(?:\s+(north|south|east|west|n|s|e|w|ne|nw|se|sw))?$`)
	possessivePattern   = regexp.MustCompile(`(?i)['’]s\b`)
)

// IsValidRestaurantName rejects blank, UI-label, handle-only, URL-only, and
// street-address values while allowing normal restaurant punctuation/emoji.
func IsValidRestaurantName(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 80 {
		return false
	}
	if strings.HasPrefix(name, "@") || strings.Contains(strings.ToLower(name), "http://") ||
		strings.Contains(strings.ToLower(name), "https://") || strings.Contains(name, "instagram.com") {
		return false
	}
	if addressLikePattern.MatchString(name) {
		return false
	}
	if genericCountPattern.MatchString(name) {
		return false
	}

	hasLetter := false
	normalizedChars := make([]rune, 0, len(name))
	for _, r := range strings.ToLower(name) {
		if unicode.IsLetter(r) {
			hasLetter = true
			normalizedChars = append(normalizedChars, r)
			continue
		}
		if unicode.IsDigit(r) {
			normalizedChars = append(normalizedChars, r)
			continue
		}
		normalizedChars = append(normalizedChars, ' ')
	}
	if !hasLetter {
		return false
	}
	normalized := strings.Join(strings.Fields(string(normalizedChars)), " ")
	if len([]rune(normalized)) < 2 || genericNames[normalized] {
		return false
	}
	return true
}

// PlaceNameFromDisplayName extracts a conservative venue/business name from a
// geocoder display_name. It returns "" for pure road/locality results.
func PlaceNameFromDisplayName(displayName string) string {
	parts := strings.Split(displayName, ",")
	for i := 0; i < len(parts) && i < 2; i++ {
		part := strings.TrimSpace(parts[i])
		if part == "" || isOnlyNumber(part) {
			continue
		}
		if streetLikePattern.MatchString(part) || !IsValidRestaurantName(part) {
			return ""
		}
		return part
	}
	return ""
}

// HumanizeHandle turns a handle into a readable title-cased fallback name.
func HumanizeHandle(handle string) string {
	handle = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(handle)), "@")
	replacer := strings.NewReplacer(".", " ", "_", " ", "-", " ")
	words := strings.Fields(replacer.Replace(handle))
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

// NormalizeSearchName removes possessives/punctuation/emoji for geocoder
// name/city queries while leaving the displayed restaurant name untouched.
func NormalizeSearchName(name string) string {
	name = possessivePattern.ReplaceAllString(name, "")
	var builder strings.Builder
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			builder.WriteRune(r)
			continue
		}
		builder.WriteByte(' ')
	}
	return strings.Join(strings.Fields(builder.String()), " ")
}

func isOnlyNumber(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}
