// Package caption extracts restaurant name + North American street address
// candidates from caption text using deterministic rules.
package caption

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

var (
	ErrNoAddress        = errors.New("no supported US or Canada address found in caption")
	ErrNoRestaurantName = errors.New("could not identify a restaurant name before the address")
)

// Result is the deterministic caption extraction output.
type Result struct {
	RestaurantName string
	Address        string
}

const (
	usStates = `AL|AK|AZ|AR|CA|CO|CT|DE|DC|FL|GA|HI|ID|IL|IN|IA|KS|KY|LA|ME|MD|MA|MI|MN|MS|MO|MT|NE|NV|NH|NJ|NM|NY|NC|ND|OH|OK|OR|PA|RI|SC|SD|TN|TX|UT|VT|VA|WA|WV|WI|WY`
	caProvs  = `AB|BC|MB|NB|NL|NS|NT|NU|ON|PE|QC|SK|YT`
)

var (
	streetSuffixes = `Street|St\.?|Avenue|Ave\.?|Road|Rd\.?|Boulevard|Blvd\.?|Drive|Dr\.?|Lane|Ln\.?|Way|Court|Ct\.?|Place|Pl\.?|Highway|Hwy\.?|Parkway|Pkwy\.?|Terrace|Ter\.?|Circle|Cir\.?|Trail|Trl\.?|Square|Sq\.?|Loop|Alley|Aly\.?`

	addressPattern = regexp.MustCompile(
		`(?i)(\d+[A-Za-z]?(?:-\d+)?\s+(?:[A-Za-z0-9][A-Za-z0-9.'’\- ]{0,55}?\s+)?(?:` + streetSuffixes + `)(?:\s+of\s+(?:the\s+)?[A-Za-z][A-Za-z.'’\- ]{0,45}?)?(?:\s+(?:N|S|E|W|NE|NW|SE|SW)\b\.?)?(?:\s+(?:Suite|Ste\.?|Unit|Apt\.?|#)\s*[A-Za-z0-9-]+)?)\s*,?\s+([A-Za-z][A-Za-z.'’\- ]{1,35}?)\s*,?\s+(` + usStates + `|` + caProvs + `)\b\.?\s*,?\s*(?:\d{5}(?:-\d{4})?|[A-Za-z]\d[A-Za-z][ -]?\d[A-Za-z]\d)\b`,
	)

	cuePattern = regexp.MustCompile(`(?i)\b(?:located\s+at|stop\s+by|eat\s+at|lunch\s+at|dinner\s+at|brunch\s+at|coffee\s+at|visiting|visit|trying|try|from|at)\b`)
)

// Extract parses the caption for a restaurant name and a supported address.
func Extract(caption string) (Result, error) {
	normalized := normalizeCaption(caption)
	if normalized == "" {
		return Result{}, fmt.Errorf("%w: caption is empty", ErrNoAddress)
	}

	matches := addressPattern.FindAllStringSubmatchIndex(normalized, -1)
	if len(matches) == 0 {
		return Result{}, ErrNoAddress
	}

	for _, match := range matches {
		addressStart := match[0]
		street := strings.TrimSpace(normalized[match[2]:match[3]])
		city := strings.TrimSpace(normalized[match[4]:match[5]])
		region := strings.ToUpper(strings.TrimSpace(normalized[match[6]:match[7]]))
		// Postal code follows the region group; recover it from the full match.
		address := buildAddress(street, city, region, normalized[addressStart:match[1]])

		name := extractName(normalized[:addressStart])
		if name == "" {
			continue
		}
		result := Result{RestaurantName: name, Address: address}
		if err := validateResult(result); err != nil {
			continue
		}
		return result, nil
	}

	if prefixName := extractName(normalized[:matches[0][0]]); prefixName == "" {
		return Result{}, ErrNoRestaurantName
	}
	return Result{}, ErrNoAddress
}

func normalizeCaption(caption string) string {
	caption = strings.ReplaceAll(caption, "\r\n", "\n")
	caption = strings.ReplaceAll(caption, "\r", "\n")
	caption = strings.ReplaceAll(caption, "\u00a0", " ")
	var builder strings.Builder
	previousSpace := false
	for _, r := range caption {
		if r == '\n' {
			builder.WriteRune('\n')
			previousSpace = false
			continue
		}
		if unicode.IsSpace(r) {
			if !previousSpace {
				builder.WriteByte(' ')
				previousSpace = true
			}
			continue
		}
		previousSpace = false
		builder.WriteRune(r)
	}
	lines := strings.Split(builder.String(), "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func buildAddress(street, city, region, fullMatch string) string {
	postal := ""
	// The postal code is the last token sequence in the full match.
	fields := strings.Fields(strings.TrimSpace(fullMatch))
	for _, field := range fields {
		candidate := strings.Trim(field, ",.")
		upper := strings.ToUpper(candidate)
		if looksLikePostal(upper) {
			postal = upper
		}
	}
	if postal == "" {
		// Fallback for Canadian postal codes split across two fields (A1A 1A1).
		for i := len(fields) - 2; i >= 0; i-- {
			combined := strings.ToUpper(strings.Trim(fields[i], ",.") + " " + strings.Trim(fields[i+1], ",."))
			if looksLikePostal(combined) {
				postal = combined
				break
			}
		}
	}

	address := fmt.Sprintf("%s, %s, %s", street, city, region)
	if postal != "" {
		address += " " + postal
	}
	return address
}

func looksLikePostal(value string) bool {
	if len(value) == 5 || len(value) == 10 && value[5] == '-' {
		for i, r := range value {
			if i == 5 && r == '-' {
				continue
			}
			if r < '0' || r > '9' {
				return false
			}
		}
		return true
	}
	compact := strings.ReplaceAll(value, " ", "")
	if len(compact) != 6 {
		return false
	}
	return isLetter(compact[0]) && isDigit(compact[1]) && isLetter(compact[2]) && isDigit(compact[3]) && isLetter(compact[4]) && isDigit(compact[5])
}

func isLetter(b byte) bool { return b >= 'A' && b <= 'Z' }
func isDigit(b byte) bool  { return b >= '0' && b <= '9' }

func extractName(prefix string) string {
	prefix = strings.TrimSpace(prefix)
	if prefix == "" {
		return ""
	}

	// Use the last non-empty line immediately before the address.
	lines := strings.Split(prefix, "\n")
	lastLine := ""
	for i := len(lines) - 1; i >= 0; i-- {
		if candidate := strings.TrimSpace(lines[i]); candidate != "" {
			lastLine = candidate
			break
		}
	}
	if lastLine == "" {
		return ""
	}

	lastLine = trimTrailingSeparators(lastLine)
	if colon := strings.LastIndex(lastLine, ":"); colon >= 0 && colon < len(lastLine)-1 {
		if after := strings.TrimSpace(lastLine[colon+1:]); after != "" {
			lastLine = after
		}
	}

	cues := cuePattern.FindAllStringIndex(lastLine, -1)
	if len(cues) > 0 {
		afterCue := strings.TrimSpace(lastLine[cues[len(cues)-1][1]:])
		afterCue = trimTrailingSeparators(afterCue)
		if afterCue != "" {
			lastLine = afterCue
		}
	}

	lastLine = trimName(lastLine)
	if lastLine == "" {
		return ""
	}
	hasLetter := false
	for _, r := range lastLine {
		if unicode.IsLetter(r) {
			hasLetter = true
			break
		}
	}
	if !hasLetter || len(lastLine) < 2 || len(lastLine) > 80 {
		return ""
	}
	return lastLine
}

func trimTrailingSeparators(value string) string {
	value = strings.TrimSpace(value)
	for {
		trimmed := strings.TrimRightFunc(value, func(r rune) bool {
			return unicode.IsSpace(r) || unicode.IsSymbol(r) || r == ',' || r == ';' || r == ':' || r == '|' || r == '•' || r == '·'
		})
		if trimmed == value {
			return value
		}
		value = strings.TrimSpace(trimmed)
	}
}

func trimName(value string) string {
	value = strings.TrimSpace(value)
	value = strings.TrimLeftFunc(value, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsSymbol(r) || unicode.IsPunct(r)
	})
	value = strings.TrimSpace(value)
	value = strings.Trim(value, "\"'“”‘’")
	value = strings.TrimSpace(value)
	value = strings.TrimRight(value, ",;:-–— ")
	value = strings.TrimSpace(value)
	// Remove trailing conversational filler that commonly follows a cue.
	lower := strings.ToLower(value)
	for _, suffix := range []string{" tonight", " today", " this weekend", " for lunch", " for dinner", " for brunch"} {
		if strings.HasSuffix(lower, suffix) {
			value = strings.TrimSpace(value[:len(value)-len(suffix)])
			lower = strings.ToLower(value)
			break
		}
	}
	return strings.TrimSpace(value)
}

func validateResult(result Result) error {
	if result.RestaurantName == "" {
		return ErrNoRestaurantName
	}
	if result.Address == "" {
		return ErrNoAddress
	}
	return nil
}
