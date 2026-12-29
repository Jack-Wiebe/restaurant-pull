package caption

import (
	"errors"
	"strings"
	"testing"
)

func TestExtractUSAndCanadaCaptionAddresses(t *testing.T) {
	tests := []struct {
		name       string
		caption    string
		wantName   string
		wantStreet string
	}{
		{
			name:       "cue at with US address",
			caption:    "Lunch at Joe's Pizza, 7 Carmine St, New York, NY 10014 — best slice in the city.",
			wantName:   "Joe's Pizza",
			wantStreet: "7 Carmine St, New York, NY 10014",
		},
		{
			name:       "emoji multiline new york",
			caption:    "📍 Via Carota\n51 Grove St, New York, NY 10014\nTrying it tonight",
			wantName:   "Via Carota",
			wantStreet: "51 Grove St, New York, NY 10014",
		},
		{
			name:       "canadian address",
			caption:    "Dinner at Pai Northern Thai Kitchen\n18 Duncan St, Toronto, ON M5H 3G8",
			wantName:   "Pai Northern Thai Kitchen",
			wantStreet: "18 Duncan St, Toronto, ON M5H 3G8",
		},
		{
			name:       "em dash separator",
			caption:    "Try Lilia — 567 Union Ave, Brooklyn, NY 11211",
			wantName:   "Lilia",
			wantStreet: "567 Union Ave, Brooklyn, NY 11211",
		},
		{
			name:       "unit address",
			caption:    "Stop by Katz's Delicatessen, 205 E Houston St, New York, NY 10002",
			wantName:   "Katz's Delicatessen",
			wantStreet: "205 E Houston St, New York, NY 10002",
		},
		{
			name:       "full street suffix",
			caption:    "Brunch at The Smith, 55 Avenue of the Americas, New York, NY 10011",
			wantName:   "The Smith",
			wantStreet: "55 Avenue of the Americas, New York, NY 10011",
		},
		{
			name:       "quetzal emoji parenthetical",
			caption:    "📍Quetzal (419 College St, Toronto, ON M5T 1T1)",
			wantName:   "Quetzal",
			wantStreet: "419 College St, Toronto, ON M5T 1T1",
		},
		{
			name:       "balanced trailing parenthetical stripped",
			caption:    "Dinner at Joe's Pizza (Downtown), 7 Carmine St, New York, NY 10014",
			wantName:   "Joe's Pizza",
			wantStreet: "7 Carmine St, New York, NY 10014",
		},
		{
			name:       "multiple trailing parentheticals stripped",
			caption:    "Try Quetzal (Downtown) [patio] {summer}, 419 College St, Toronto, ON M5T 1T1",
			wantName:   "Quetzal",
			wantStreet: "419 College St, Toronto, ON M5T 1T1",
		},
		{
			name:       "unmatched trailing opening bracket stripped",
			caption:    "Lunch at Quetzal (, 419 College St, Toronto, ON M5T 1T1",
			wantName:   "Quetzal",
			wantStreet: "419 College St, Toronto, ON M5T 1T1",
		},
		{
			name:       "interior parentheses preserved",
			caption:    "Dinner at Joe's (Original) Pizza, 7 Carmine St, New York, NY 10014",
			wantName:   "Joe's (Original) Pizza",
			wantStreet: "7 Carmine St, New York, NY 10014",
		},
		{
			name: "full quetzal caption context",
			caption: "Michelin mexican spot in toronto 🌟🇲🇽\n\n" +
				"@quetzaltoronto is an upscale mexican restaurant with a michelin star that cooks all their food on an open 28ft wood fire 🔥\n\n" +
				"📍Quetzal (419 College St, Toronto, ON M5T 1T1)\n\n" +
				"#torontofood #michelin #torontoeats",
			wantName:   "Quetzal",
			wantStreet: "419 College St, Toronto, ON M5T 1T1",
		},
		{
			name:       "canadian postal space and lowercase",
			caption:    "visit bar isabel, 797 queen st w, toronto, on m6j 1g1",
			wantName:   "bar isabel",
			wantStreet: "797 queen st w, toronto, ON M6J 1G1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Extract(tt.caption)
			if err != nil {
				t.Fatalf("Extract() error = %v", err)
			}
			if got.RestaurantName != tt.wantName {
				t.Errorf("RestaurantName = %q, want %q", got.RestaurantName, tt.wantName)
			}
			if got.Address != tt.wantStreet {
				t.Errorf("Address = %q, want %q", got.Address, tt.wantStreet)
			}
		})
	}
}

func TestExtractFailures(t *testing.T) {
	tests := []struct {
		name    string
		caption string
		wantErr error
	}{
		{name: "no address", caption: "Lunch at Joe's Pizza — best slice in the city.", wantErr: ErrNoAddress},
		{name: "non-North-America address", caption: "Try Dishoom, 12 Upper St Martin's Ln, London, UK", wantErr: ErrNoAddress},
		{name: "no restaurant name", caption: "7 Carmine St, New York, NY 10014", wantErr: ErrNoRestaurantName},
		{name: "numeric noise not an address", caption: "I ate 2 slices at 3pm, 100 times better than before", wantErr: ErrNoAddress},
		{name: "empty caption", caption: "   \n  ", wantErr: ErrNoAddress},
		{name: "address without city region fills", caption: "Joe's Pizza, 7 Carmine St", wantErr: ErrNoAddress},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Extract(tt.caption)
			if err == nil {
				t.Fatalf("Extract() = %+v, want error", got)
			}
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestExtractHandlesDuplicateWhitespaceAndLineBreaks(t *testing.T) {
	got, err := Extract("  Dinner   at   Lucali \r\n\r\n575 Henry St,   Brooklyn, NY 11231  ")
	if err != nil {
		t.Fatalf("Extract() error = %v", err)
	}
	if got.RestaurantName != "Lucali" {
		t.Errorf("RestaurantName = %q, want Lucali", got.RestaurantName)
	}
	if got.Address != "575 Henry St, Brooklyn, NY 11231" {
		t.Errorf("Address = %q", got.Address)
	}
}

func TestFindAddressCandidatesFullAndPartial(t *testing.T) {
	text := "We went to @jssteakfrites & they did not disappoint!\n\n📍577 College St.\n\nThe steaks were perfect."
	candidates := FindAddressCandidates(text)
	if len(candidates) != 1 {
		t.Fatalf("FindAddressCandidates() len = %d, want 1: %+v", len(candidates), candidates)
	}
	if candidates[0].Complete || candidates[0].Address != "577 College St" {
		t.Errorf("candidate = %+v, want partial 577 College St", candidates[0])
	}

	full := FindAddressCandidates("Lunch at Joe's Pizza, 7 Carmine St, New York, NY 10014 — great.")
	if len(full) != 1 || !full[0].Complete || full[0].Address != "7 Carmine St, New York, NY 10014" {
		t.Errorf("full candidates = %+v", full)
	}

	both := FindAddressCandidates("Stop by Via Carota at 51 Grove St, New York, NY 10014, then try 577 College St.")
	if len(both) < 2 {
		t.Fatalf("both candidates = %+v, want full + partial", both)
	}
	if !both[0].Complete || both[0].Address != "51 Grove St, New York, NY 10014" {
		t.Errorf("first candidate = %+v, want full Via Carota address", both[0])
	}
	hasPartial := false
	for _, candidate := range both[1:] {
		if !candidate.Complete && strings.HasPrefix(candidate.Address, "577 College St") {
			hasPartial = true
		}
	}
	if !hasPartial {
		t.Errorf("missing partial candidate in %+v", both)
	}
}

func TestFindAddressCandidatesIgnoresMetaDescriptionFalsePositive(t *testing.T) {
	text := "22K Followers, 784 Following, 625 Posts - See Instagram photos and videos from J's Steak Frites (@jssteakfrites)"
	if candidates := FindAddressCandidates(text); len(candidates) != 0 {
		t.Errorf("FindAddressCandidates(meta) = %+v, want none", candidates)
	}
}

func TestCityHintsFromHashtagsAndText(t *testing.T) {
	hints := CityHints("One of the best steaks at @jssteakfrites #torontofoodies #torontorestaurants #torontolife")
	if len(hints) == 0 || hints[0] != "toronto" {
		t.Errorf("CityHints() = %v, want toronto first", hints)
	}
	for _, hint := range hints {
		if hint == "torontofoodies" || hint == "torontorestaurants" {
			t.Errorf("CityHints() kept unstripped hashtag: %v", hints)
		}
	}

	hints = CityHints("Great dinner in Toronto tonight")
	found := false
	for _, hint := range hints {
		if hint == "toronto" {
			found = true
		}
	}
	if !found {
		t.Errorf("CityHints(text) = %v, want toronto", hints)
	}
}

func TestExtractNameFromText(t *testing.T) {
	got := ExtractNameFromText("Dinner at Joe's Pizza (Downtown), 7 Carmine St, New York, NY 10014")
	if got != "Joe's Pizza" {
		t.Errorf("ExtractNameFromText() = %q, want Joe's Pizza", got)
	}
	if got := ExtractNameFromText("No address in this text"); got != "" {
		t.Errorf("ExtractNameFromText() = %q, want empty", got)
	}
}

func TestExtractAllMultipleRestaurants(t *testing.T) {
	caption := "Lunch at Joe's Pizza, 7 Carmine St, New York, NY 10014, then Via Carota, 51 Grove St, New York, NY 10014 for dinner."
	got := ExtractAll(caption)
	if len(got) != 2 {
		t.Fatalf("ExtractAll() len = %d, want 2: %+v", len(got), got)
	}
	if got[0].RestaurantName != "Joe's Pizza" || got[0].Address != "7 Carmine St, New York, NY 10014" {
		t.Errorf("result[0] = %+v", got[0])
	}
	if got[1].RestaurantName != "Via Carota" || got[1].Address != "51 Grove St, New York, NY 10014" {
		t.Errorf("result[1] = %+v", got[1])
	}

	newlineCaption := "📍 Joe's Pizza\n7 Carmine St, New York, NY 10014\n📍 Via Carota\n51 Grove St, New York, NY 10014"
	got = ExtractAll(newlineCaption)
	if len(got) != 2 || got[0].RestaurantName != "Joe's Pizza" || got[1].RestaurantName != "Via Carota" {
		t.Errorf("ExtractAll(newline) = %+v", got)
	}

	// Extract keeps first-result behavior.
	first, err := Extract(caption)
	if err != nil || first.RestaurantName != "Joe's Pizza" {
		t.Errorf("Extract() = %+v, %v", first, err)
	}

	if got := ExtractAll("no addresses here"); len(got) != 0 {
		t.Errorf("ExtractAll(no address) = %+v, want none", got)
	}
}
