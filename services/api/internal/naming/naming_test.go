package naming

import "testing"

func TestIsValidRestaurantName(t *testing.T) {
	valid := []string{
		"J's Steak Frites",
		"Nagi Sushi 🍣",
		"Di Rienzo’s Grocery",
		"Moo Shu Ice Cream & Kitchen",
		"Shawarma AL Mouna",
		"Lou Fast Food",
		"bar isabel",
		"Some Place",
		"7 Numbers",
	}
	for _, name := range valid {
		if !IsValidRestaurantName(name) {
			t.Errorf("IsValidRestaurantName(%q) = false, want true", name)
		}
	}

	invalid := []string{
		"",
		"   ",
		"Posts",
		"Down chevron icon",
		"Instagram",
		"2,126 Followers",
		"12 Posts",
		"@shawarma.almouna",
		"https://example.com/menu",
		"🍣🍣",
		"12345",
		"1266 Wellington Street West",
		"123 Queen St W",
		"577 College St",
	}
	for _, name := range invalid {
		if IsValidRestaurantName(name) {
			t.Errorf("IsValidRestaurantName(%q) = true, want false", name)
		}
	}
}

func TestPlaceNameFromDisplayName(t *testing.T) {
	tests := map[string]string{
		"Shawarma AL Mouna, 1266, Wellington Street West, Ottawa, Ontario, K1Y 3A5, Canada": "Shawarma AL Mouna",
		"Nagi Sushi, 2208, St. Joseph Boulevard, Ottawa, Ontario, Canada":                   "Nagi Sushi",
		"Wellington Street, Centretown, Somerset, Ottawa, Ontario, K1P 6L1, Canada":         "",
		"1266, Wellington Street West, Ottawa, Ontario, Canada":                             "",
		"": "",
	}
	for display, want := range tests {
		if got := PlaceNameFromDisplayName(display); got != want {
			t.Errorf("PlaceNameFromDisplayName(%q) = %q, want %q", display, got, want)
		}
	}
}

func TestHumanizeHandle(t *testing.T) {
	tests := map[string]string{
		"shawarma.almouna": "Shawarma Almouna",
		"loufastfood":      "Loufastfood",
		"moo_shu_ice":      "Moo Shu Ice",
		"":                 "",
	}
	for handle, want := range tests {
		if got := HumanizeHandle(handle); got != want {
			t.Errorf("HumanizeHandle(%q) = %q, want %q", handle, got, want)
		}
	}
}

func TestNormalizeSearchName(t *testing.T) {
	tests := map[string]string{
		"Di Rienzo’s Grocery":  "Di Rienzo Grocery",
		"Joe's Pizza":          "Joe Pizza",
		"Nagi Sushi 🍣":         "Nagi Sushi",
		"  Moo Shu & Kitchen ": "Moo Shu Kitchen",
	}
	for name, want := range tests {
		if got := NormalizeSearchName(name); got != want {
			t.Errorf("NormalizeSearchName(%q) = %q, want %q", name, got, want)
		}
	}
}
