// Package caption extracts restaurant name + North American street address
// candidates from caption text using deterministic rules.
package caption

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/naming"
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
	streetSuffixes   = `Street\b|St\b\.?|Avenue\b|Ave\b\.?|Road\b|Rd\b\.?|Boulevard\b|Blvd\b\.?|Drive\b|Dr\b\.?|Lane\b|Ln\b\.?|Way\b|Court\b|Ct\b\.?|Place\b|Pl\b\.?|Highway\b|Hwy\b\.?|Parkway\b|Pkwy\b\.?|Terrace\b|Ter\b\.?|Circle\b|Cir\b\.?|Trail\b|Trl\b\.?|Square\b|Sq\b\.?|Loop\b|Alley\b|Aly\b\.?`
	directionalWords = `N\b\.?|North\b|S\b\.?|South\b|E\b\.?|East\b|W\b\.?|West\b|NE\b\.?|Northeast\b|NW\b\.?|Northwest\b|SE\b\.?|Southeast\b|SW\b\.?|Southwest\b`

	addressPattern = regexp.MustCompile(
		`(?i)(\d+[A-Za-z]?(?:-\d+)?\s+(?:[A-Za-z0-9][A-Za-z0-9.'’\- ]{0,55}?\s+)?(?:` + streetSuffixes + `)(?:\s+of\s+(?:the\s+)?[A-Za-z][A-Za-z.'’\- ]{0,45}?)?(?:\s+(?:` + directionalWords + `))?(?:\s+(?:Suite|Ste\.?|Unit|Apt\.?|#)\s*[A-Za-z0-9-]+)?)\s*,?\s+([A-Za-z][A-Za-z.'’\- ]{1,35}?)\s*,?\s+(` + usStates + `|` + caProvs + `)\b\.?\s*,?\s*(?:\d{5}(?:-\d{4})?|[A-Za-z]\d[A-Za-z][ -]?\d[A-Za-z]\d)\b`,
	)

	cuePattern = regexp.MustCompile(`(?i)\b(?:located\s+at|stop\s+by|eat\s+at|lunch\s+at|dinner\s+at|brunch\s+at|coffee\s+at|visiting|visit|trying|try|from|at)\b`)

	partialAddressPattern = regexp.MustCompile(
		`(?i)(\d+[A-Za-z]?(?:-\d+)?\s+(?:[A-Za-z0-9][A-Za-z0-9.'’\- ]{0,55}?\s+)?(?:` + streetSuffixes + `)(?:\s+of\s+(?:the\s+)?[A-Za-z][A-Za-z.'’\- ]{0,45}?)?(?:\s+(?:` + directionalWords + `))?(?:\s+(?:Suite|Ste\.?|Unit|Apt\.?|#)\s*[A-Za-z0-9-]+)?)`,
	)

	hashtagPattern     = regexp.MustCompile(`#([\p{L}\p{N}_]{2,})`)
	capitalizedPattern = regexp.MustCompile(`\b([A-Z][a-z]{2,})\b`)

	leadingConnectorPattern = regexp.MustCompile(`(?i)^(?:and\s+then|then|and|also|next|plus|finally|followed\s+by|or)\b[\s,:;.\-–—]*`)

	listItemPattern      = regexp.MustCompile(`(?m)^[ \t]*(?:\d+[.)]|[-*•])[ \t]+(.+?)[ \t]*$`)
	leadingHandlePattern = regexp.MustCompile(`^@([A-Za-z0-9._]{1,30})(?:$|[^A-Za-z0-9._])`)
	listedNameCuePattern = regexp.MustCompile(`(?i)\s+(?:for|is|has|serves|serve|makes|make|does|with|on|at|in|near|from|by|to)\s+|\s+[-–—:]\s+`)

	intersectionLinePattern = regexp.MustCompile(`(?i)^([A-Za-z][A-Za-z.'’\- ]{0,29}?)\s+(?:&|and)\s+([A-Za-z][A-Za-z.'’\- ]{0,29}?)(?:\s+[-–—:(].*)?$`)
)

// AddressCandidate is a street address clue, either complete or partial.
type AddressCandidate struct {
	Address  string
	Complete bool
}

// Extract parses the caption for the first restaurant name and supported address.
func Extract(caption string) (Result, error) {
	normalized := normalizeCaption(caption)
	if normalized == "" {
		return Result{}, fmt.Errorf("%w: caption is empty", ErrNoAddress)
	}

	matches := addressPattern.FindAllStringSubmatchIndex(normalized, -1)
	if len(matches) == 0 {
		return Result{}, ErrNoAddress
	}

	results := resultsFromMatches(normalized, matches)
	if len(results) == 0 {
		if prefixName := extractName(normalized[:matches[0][2]]); prefixName == "" {
			return Result{}, ErrNoRestaurantName
		}
		return Result{}, ErrNoAddress
	}
	return results[0], nil
}

// ExtractAll parses every complete restaurant name + address pair in a caption.
func ExtractAll(caption string) []Result {
	normalized := normalizeCaption(caption)
	if normalized == "" {
		return nil
	}
	matches := addressPattern.FindAllStringSubmatchIndex(normalized, -1)
	if len(matches) == 0 {
		return nil
	}
	return resultsFromMatches(normalized, matches)
}

func resultsFromMatches(normalized string, matches [][]int) []Result {
	results := make([]Result, 0, len(matches))
	previousEnd := 0
	for _, match := range matches {
		addressStart := match[2]
		address := addressFromMatch(normalized, match)
		segment := normalized[previousEnd:addressStart]
		previousEnd = match[1]

		name := extractName(segment)
		if name == "" {
			continue
		}
		result := Result{RestaurantName: name, Address: address}
		if err := validateResult(result); err != nil {
			continue
		}
		results = append(results, result)
	}
	return results
}

func addressFromMatch(normalized string, match []int) string {
	street := strings.TrimSpace(normalized[match[2]:match[3]])
	city := strings.TrimSpace(normalized[match[4]:match[5]])
	region := strings.ToUpper(strings.TrimSpace(normalized[match[6]:match[7]]))
	return buildAddress(street, city, region, normalized[match[0]:match[1]])
}

// FindAddressCandidates returns complete US/Canada addresses first, then
// street-level partial addresses (for example "577 College St").
func FindAddressCandidates(text string) []AddressCandidate {
	normalized := normalizeCaption(text)
	if normalized == "" {
		return nil
	}

	fullMatches := addressPattern.FindAllStringSubmatchIndex(normalized, -1)
	fullRanges := make([][2]int, 0, len(fullMatches))
	candidates := make([]AddressCandidate, 0, len(fullMatches)+2)
	seen := make(map[string]bool)

	for _, match := range fullMatches {
		address := addressFromMatch(normalized, match)
		fullRanges = append(fullRanges, [2]int{match[2], match[1]})
		key := strings.ToLower(address)
		if !seen[key] {
			seen[key] = true
			candidates = append(candidates, AddressCandidate{Address: address, Complete: true})
		}
	}

	for _, match := range partialAddressPattern.FindAllStringSubmatchIndex(normalized, -1) {
		start, end := match[2], match[3]
		if overlapsAny(start, end, fullRanges) {
			continue
		}
		address := strings.TrimSpace(normalized[start:end])
		address = strings.TrimRight(address, " ,.;:-")
		address = strings.Join(strings.Fields(address), " ")
		if address == "" {
			continue
		}
		key := strings.ToLower(address)
		if seen[key] {
			continue
		}
		seen[key] = true
		candidates = append(candidates, AddressCandidate{Address: address, Complete: false})
	}
	return candidates
}

func overlapsAny(start, end int, ranges [][2]int) bool {
	for _, r := range ranges {
		if start < r[1] && end > r[0] {
			return true
		}
	}
	return false
}

// ListedCandidate is a restaurant/handle entry from a numbered or bulleted
// caption list.
type ListedCandidate struct {
	Name   string
	Handle string
}

// FindListedCandidates parses numbered or bulleted caption entries. A line
// starting with @handle yields Handle; otherwise the leading restaurant name
// before descriptive wording yields Name.
func FindListedCandidates(text string) []ListedCandidate {
	normalized := normalizeCaption(text)
	if normalized == "" {
		return nil
	}
	candidates := make([]ListedCandidate, 0, 4)
	seen := make(map[string]bool)
	for _, match := range listItemPattern.FindAllStringSubmatch(normalized, -1) {
		line := strings.TrimSpace(match[1])
		if line == "" {
			continue
		}
		if handleMatch := leadingHandlePattern.FindStringSubmatch(line); handleMatch != nil {
			handle := strings.ToLower(handleMatch[1])
			key := "handle:" + handle
			if !seen[key] {
				seen[key] = true
				candidates = append(candidates, ListedCandidate{Handle: handle})
			}
			continue
		}
		name := extractListedName(line)
		if name == "" {
			continue
		}
		key := "name:" + strings.ToLower(naming.NormalizeSearchName(name))
		if !seen[key] {
			seen[key] = true
			candidates = append(candidates, ListedCandidate{Name: name})
		}
	}
	return candidates
}

func extractListedName(line string) string {
	name := line
	if loc := listedNameCuePattern.FindStringIndex(name); loc != nil {
		name = name[:loc[0]]
	}
	name = strings.TrimSpace(name)
	name = strings.Trim(name, " \t,;:.-–—•·|\"'“”‘’")
	name = strings.TrimSpace(stripTrailingParentheticals(name))
	if !naming.IsValidRestaurantName(name) {
		return ""
	}
	return name
}

// IntersectionCandidate is a location-style bio entry such as "Kent & Slater".
type IntersectionCandidate struct {
	First  string
	Second string
}

// Query builds a Nominatim intersection query with an optional city hint.
func (c IntersectionCandidate) Query(city string) string {
	label := strings.TrimSpace(c.First) + " / " + strings.TrimSpace(c.Second)
	if city = strings.TrimSpace(city); city != "" {
		return label + ", " + city
	}
	return label
}

var intersectionStopWords = map[string]bool{
	"food": true, "drink": true, "drinks": true, "coffee": true, "brunch": true,
	"lunch": true, "dinner": true, "breakfast": true, "dessert": true, "desserts": true,
	"beer": true, "wine": true, "cocktails": true, "eats": true, "dining": true,
	"kitchen": true, "service": true, "hours": true, "open": true, "closed": true,
}

// FindIntersectionCandidates extracts conservative intersection location lines
// from profile bio text. Lines require a location cue (pin emoji, "location",
// "located at", or "corner of") to avoid treating ordinary "X & Y" phrases as
// addresses.
func FindIntersectionCandidates(text string) []IntersectionCandidate {
	normalized := normalizeCaption(text)
	if normalized == "" {
		return nil
	}
	candidates := make([]IntersectionCandidate, 0, 2)
	seen := make(map[string]bool)
	for _, line := range strings.Split(normalized, "\n") {
		raw, ok := stripIntersectionCue(line)
		if !ok {
			continue
		}
		match := intersectionLinePattern.FindStringSubmatch(raw)
		if match == nil {
			continue
		}
		first := cleanIntersectionStreet(match[1])
		second := cleanIntersectionStreet(match[2])
		if !validIntersectionStreet(first) || !validIntersectionStreet(second) {
			continue
		}
		key := strings.ToLower(first + " / " + second)
		if seen[key] {
			continue
		}
		seen[key] = true
		candidates = append(candidates, IntersectionCandidate{First: first, Second: second})
	}
	return candidates
}

func stripIntersectionCue(line string) (string, bool) {
	raw := strings.TrimSpace(line)
	for _, pin := range []string{"📍", "📌"} {
		if strings.HasPrefix(raw, pin) {
			raw = strings.TrimSpace(strings.TrimPrefix(raw, pin))
			raw = strings.TrimSpace(strings.TrimPrefix(raw, "\uFE0F"))
			return raw, raw != ""
		}
	}
	lower := strings.ToLower(raw)
	for _, prefix := range []string{"location:", "location ", "located at ", "corner of "} {
		if strings.HasPrefix(lower, prefix) {
			raw = strings.TrimSpace(raw[len(prefix):])
			return raw, raw != ""
		}
	}
	return "", false
}

func cleanIntersectionStreet(value string) string {
	value = strings.TrimSpace(value)
	value = strings.Trim(value, " \t,;:.-–—•·|()[]")
	fields := strings.Fields(value)
	if len(fields) > 3 {
		return ""
	}
	return strings.Join(fields, " ")
}

func validIntersectionStreet(value string) bool {
	if value == "" || len([]rune(value)) > 30 {
		return false
	}
	for _, r := range value {
		if !unicode.IsLetter(r) && r != '\'' && r != '’' && r != '-' && r != ' ' {
			return false
		}
	}
	lower := strings.ToLower(value)
	for _, word := range strings.Fields(lower) {
		if intersectionStopWords[word] {
			return false
		}
	}
	return true
}

var brandHashtagPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._]{1,29}$`)

// FindBrandHashtagHandles returns hashtags whose letters/digits match a
// contiguous phrase in the caption prose (for example "Lambos Deli" +
// "#lambosdeli" → "lambosdeli"). City/generic food hashtags are excluded.
func FindBrandHashtagHandles(text string) []string {
	normalized := normalizeCaption(text)
	if normalized == "" {
		return nil
	}
	prose := hashtagPattern.ReplaceAllString(normalized, " ")
	words := alnumWords(prose)
	if len(words) == 0 {
		return nil
	}
	matchesPhrase := func(token string) bool {
		for start := 0; start < len(words); start++ {
			var joined strings.Builder
			for end := start; end < len(words) && end < start+4; end++ {
				joined.WriteString(words[end])
				if joined.String() == token {
					return true
				}
				if joined.Len() >= len(token) {
					break
				}
			}
		}
		return false
	}

	candidates := make([]string, 0, 2)
	seen := map[string]bool{}
	for _, match := range hashtagPattern.FindAllStringSubmatch(normalized, -1) {
		token := strings.ToLower(match[1])
		if !brandHashtagPattern.MatchString(token) || seen[token] || isCityOrGenericHashtag(token) {
			continue
		}
		if !matchesPhrase(token) {
			continue
		}
		seen[token] = true
		candidates = append(candidates, token)
	}
	return candidates
}

func alnumWords(value string) []string {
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

func isCityOrGenericHashtag(token string) bool {
	if cityWordStoplist[token] {
		return true
	}
	for _, suffix := range cityHashtagSuffixes {
		if token == suffix {
			return true
		}
		if strings.HasSuffix(token, suffix) && len(token) > len(suffix) {
			return true
		}
	}
	for _, prefix := range cityHashtagPrefixes {
		if strings.HasPrefix(token, prefix) && len(token) > len(prefix)+2 {
			return true
		}
	}
	return false
}

// ExtractNameFromText finds a restaurant name immediately before an address
// candidate in arbitrary text (profile bio, website text, etc.).
func ExtractNameFromText(text string) string {
	normalized := normalizeCaption(text)
	if normalized == "" {
		return ""
	}
	if match := addressPattern.FindStringSubmatchIndex(normalized); match != nil {
		return extractName(normalized[:match[2]])
	}
	if match := partialAddressPattern.FindStringSubmatchIndex(normalized); match != nil {
		return extractName(normalized[:match[2]])
	}
	return ""
}

var cityHashtagSuffixes = []string{
	"restaurants", "restaurant", "foodies", "foodie", "reviews", "review",
	"guide", "food", "eats", "life", "blog", "gram", "scene", "spots", "spot",
}
var cityHashtagPrefixes = []string{"my", "we", "our", "ilove", "love", "visit", "explore", "discover"}

var cityWordStoplist = map[string]bool{
	"the": true, "this": true, "that": true, "best": true, "steak": true,
	"steaks": true, "night": true, "halal": true, "dinner": true, "lunch": true,
	"brunch": true, "trying": true, "michelin": true, "mexican": true, "one": true,
	"follow": true, "finding": true, "great": true, "unlimited": true, "from": true,
	"for": true, "with": true, "our": true, "their": true, "located": true,
	"visit": true, "menu": true, "food": true, "restaurant": true,
	"restaurants": true, "featured": true, "recommend": true, "spot": true,
	"foodies": true, "foodie": true, "eating": true, "eats": true,
	"yum": true, "yummy": true, "posts": true, "instagram": true,
	"followers": true, "following": true, "likes": true, "comments": true,
	"see": true, "more": true,
}

// CityHints derives likely city/locality tokens from caption, profile, or page
// text. Hashtag-derived hints are prioritized and, when present, are used
// without falling through to arbitrary capitalized caption words. Hashtags
// that merely contain another city hint (for example #bestfoodtoronto when
// #toronto is present) are ignored.
func CityHints(texts ...string) []string {
	seen := make(map[string]bool)
	hints := make([]string, 0, 4)
	add := func(value string) bool {
		value = strings.ToLower(strings.TrimSpace(value))
		value = strings.Trim(value, ".,;:!?()[]{}#")
		if len([]rune(value)) < 4 || seen[value] || cityWordStoplist[value] {
			return false
		}
		seen[value] = true
		hints = append(hints, value)
		return true
	}

	rawHashtagHints := make([]string, 0, 4)
	rawSeen := map[string]bool{}
	for _, text := range texts {
		for _, match := range hashtagPattern.FindAllStringSubmatch(text, -1) {
			token := strings.ToLower(match[1])
			stripped := token
			for _, suffix := range cityHashtagSuffixes {
				if strings.HasSuffix(stripped, suffix) && len(stripped) > len(suffix) {
					stripped = strings.TrimSuffix(stripped, suffix)
					break
				}
			}
			for _, prefix := range cityHashtagPrefixes {
				if strings.HasPrefix(stripped, prefix) && len(stripped) > len(prefix)+2 {
					stripped = strings.TrimPrefix(stripped, prefix)
					break
				}
			}
			stripped = strings.ToLower(strings.Trim(stripped, ".,;:!?()[]{}#"))
			if len([]rune(stripped)) < 4 || rawSeen[stripped] || cityWordStoplist[stripped] {
				continue
			}
			rawSeen[stripped] = true
			rawHashtagHints = append(rawHashtagHints, stripped)
		}
	}
	hashtagCount := 0
	for i, token := range rawHashtagHints {
		composite := false
		for j, other := range rawHashtagHints {
			if i == j || len([]rune(other)) < 4 {
				continue
			}
			if token != other && strings.Contains(token, other) {
				composite = true
				break
			}
		}
		if composite {
			continue
		}
		if add(token) {
			hashtagCount++
		}
	}
	if hashtagCount == 0 {
		for _, text := range texts {
			for _, match := range capitalizedPattern.FindAllStringSubmatch(text, -1) {
				add(match[1])
			}
		}
	}
	if len(hints) > 8 {
		hints = hints[:8]
	}
	return hints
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
	value = stripTrailingParentheticals(value)
	value = trimLeadingConnectors(value)
	value = strings.Trim(value, "\"'“”‘’")
	value = trimNameSeparators(value)
	// Remove trailing conversational filler that commonly follows a cue.
	lower := strings.ToLower(value)
	for _, suffix := range []string{" tonight", " today", " this weekend", " for lunch", " for dinner", " for brunch"} {
		if strings.HasSuffix(lower, suffix) {
			value = strings.TrimSpace(value[:len(value)-len(suffix)])
			lower = strings.ToLower(value)
			break
		}
	}
	return trimNameSeparators(value)
}

func trimLeadingConnectors(value string) string {
	for {
		match := leadingConnectorPattern.FindStringIndex(value)
		if match == nil || match[0] != 0 {
			return strings.TrimSpace(value)
		}
		value = strings.TrimSpace(value[match[1]:])
	}
}

func trimNameSeparators(value string) string {
	return strings.TrimRightFunc(strings.TrimSpace(value), func(r rune) bool {
		if isBracketRune(r) {
			return false
		}
		return unicode.IsSpace(r) || unicode.IsSymbol(r) || unicode.IsPunct(r)
	})
}

func isBracketRune(r rune) bool {
	switch r {
	case '(', ')', '[', ']', '{', '}':
		return true
	default:
		return false
	}
}

func matchingOpenBracket(close rune) rune {
	switch close {
	case ')':
		return '('
	case ']':
		return '['
	case '}':
		return '{'
	default:
		return 0
	}
}

func matchingCloseBracket(open rune) rune {
	switch open {
	case '(':
		return ')'
	case '[':
		return ']'
	case '{':
		return '}'
	default:
		return 0
	}
}

// stripTrailingParentheticals removes trailing bracketed suffixes, both
// balanced and unmatched, from a restaurant name candidate.
func stripTrailingParentheticals(value string) string {
	for {
		value = trimNameSeparators(value)
		if value == "" {
			return value
		}
		runes := []rune(value)
		last := runes[len(runes)-1]

		if open := matchingOpenBracket(last); open != 0 {
			depth := 1
			cutIndex := -1
			for i := len(runes) - 2; i >= 0; i-- {
				switch runes[i] {
				case last:
					depth++
				case open:
					depth--
					if depth == 0 {
						cutIndex = i
					}
				}
				if cutIndex >= 0 {
					break
				}
			}
			if cutIndex >= 0 {
				value = string(runes[:cutIndex])
			} else {
				// Unmatched trailing closing bracket: drop it and re-trim.
				value = string(runes[:len(runes)-1])
			}
			continue
		}

		if matchingCloseBracket(last) != 0 {
			// Trailing unmatched opening bracket: drop it and everything after it.
			value = string(runes[:len(runes)-1])
			continue
		}

		// Also drop an unclosed trailing parenthetical containing text.
		if openIndex := lastUnmatchedOpeningBracket(runes); openIndex >= 0 {
			value = string(runes[:openIndex])
			continue
		}

		return value
	}
}

func lastUnmatchedOpeningBracket(runes []rune) int {
	stack := make([]int, 0, 2)
	for i, r := range runes {
		if matchingCloseBracket(r) != 0 {
			stack = append(stack, i)
			continue
		}
		if matchingOpenBracket(r) != 0 && len(stack) > 0 {
			top := runes[stack[len(stack)-1]]
			if matchingCloseBracket(top) == r {
				stack = stack[:len(stack)-1]
			}
		}
	}
	if len(stack) == 0 {
		return -1
	}
	return stack[0]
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
