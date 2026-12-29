package dedupe

import "testing"

func TestNormalizeAddressCanonicalizesStreetTokens(t *testing.T) {
	got := NormalizeAddress("577 College St.")
	if got != "577 college street" {
		t.Errorf("NormalizeAddress() = %q, want 577 college street", got)
	}
	got = NormalizeAddress("123 Queen St W, Toronto, ON M5H 2N2")
	if got != "123 queen street west" {
		t.Errorf("NormalizeAddress() = %q, want 123 queen street west", got)
	}
}

func TestIsDuplicateByAddressOrNameCity(t *testing.T) {
	tests := []struct {
		name          string
		nameA, addrA  string
		nameB, addrB  string
		wantDuplicate bool
	}{
		{
			name:          "street suffix and city variant",
			nameA:         "Quetzal",
			addrA:         "419 College St, Toronto, ON M5T 1T1",
			nameB:         "Quetzal",
			addrB:         "419 College Street, Toronto, Ontario M5T 1T1",
			wantDuplicate: true,
		},
		{
			name:          "caption vs geocoded concise",
			nameA:         "Joe's Pizza",
			addrA:         "7 Carmine St, New York, NY 10014",
			nameB:         "Joe's Pizza",
			addrB:         "7 Carmine Street, New York, New York 10014",
			wantDuplicate: true,
		},
		{
			name:          "different branches same restaurant",
			nameA:         "Joe's Pizza",
			addrA:         "7 Carmine St, New York, NY 10014",
			nameB:         "Joe's Pizza",
			addrB:         "150 East 14th Street, New York, NY 10003",
			wantDuplicate: false,
		},
		{
			name:          "name and city fallback when one street is missing",
			nameA:         "Some Place",
			addrA:         "10 King St, Toronto, ON M5H 2N2",
			nameB:         "Some Place",
			addrB:         "Toronto, ON M5H 2N2",
			wantDuplicate: true,
		},
		{
			name:          "same address different name",
			nameA:         "Restaurant A",
			addrA:         "100 King St, Toronto, ON M5H 2N2",
			nameB:         "Restaurant B",
			addrB:         "100 King Street, Toronto, Ontario M5H 2N2",
			wantDuplicate: true,
		},
		{
			name:          "different restaurant different address",
			nameA:         "Restaurant A",
			addrA:         "100 King St, Toronto, ON M5H 2N2",
			nameB:         "Restaurant B",
			addrB:         "200 King St, Toronto, ON M5H 2N2",
			wantDuplicate: false,
		},
		{
			name:          "display name with leading amenity",
			nameA:         "J's Steak Frites",
			addrA:         "577 College Street, Toronto, Ontario M6G 1B2",
			nameB:         "J's",
			addrB:         "J's, 577, College Street, Trinity-Bellwoods, University—Rosedale, Toronto, Ontario, M6G 1B2, Canada",
			wantDuplicate: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsDuplicate(tt.nameA, tt.addrA, tt.nameB, tt.addrB); got != tt.wantDuplicate {
				t.Errorf("IsDuplicate() = %v, want %v", got, tt.wantDuplicate)
			}
			if got := IsDuplicate(tt.nameB, tt.addrB, tt.nameA, tt.addrA); got != tt.wantDuplicate {
				t.Errorf("IsDuplicate(reversed) = %v, want %v", got, tt.wantDuplicate)
			}
		})
	}
}
