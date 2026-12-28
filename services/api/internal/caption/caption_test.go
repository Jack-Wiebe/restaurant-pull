package caption

import (
	"errors"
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
