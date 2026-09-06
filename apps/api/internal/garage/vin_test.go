package garage

import "testing"

func TestNormalizeVIN(t *testing.T) {
	tests := map[string]string{
		"1hgcm82633a004352":     "1HGCM82633A004352",
		"  WBA3A5C51DF123456 ":  "WBA3A5C51DF123456",
		"WBA-3A5C5-1DF123456":   "WBA3A5C51DF123456",
		"WBA 3A5C5 1DF123456":   "WBA3A5C51DF123456",
	}
	for input, want := range tests {
		if got := NormalizeVIN(input); got != want {
			t.Errorf("NormalizeVIN(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestValidateVIN(t *testing.T) {
	if err := ValidateVIN("1HGCM82633A004352"); err != nil {
		t.Errorf("expected a valid VIN to pass: %v", err)
	}

	tests := []struct {
		name string
		vin  string
	}{
		{"too short", "1HGCM82633A00435"},
		{"too long", "1HGCM82633A0043525"},
		{"contains I", "1HGCM82633A00435I"},
		{"contains O", "1HGCM82633A00435O"},
		{"contains Q", "1HGCM82633A00435Q"},
		{"empty", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateVIN(tc.vin); err == nil {
				t.Errorf("expected %s to be rejected", tc.name)
			}
		})
	}
}

// The check digit is reported, never enforced — an imported or pre-1981 vehicle
// legitimately fails it and must still be addable (§01).
func TestCheckDigitIsAdvisoryOnly(t *testing.T) {
	const validCheckDigit = "1HGCM82633A004352"
	if !CheckDigitValid(validCheckDigit) {
		t.Errorf("expected %s to pass the check digit", validCheckDigit)
	}

	// Same VIN with the check digit deliberately wrong.
	const badCheckDigit = "1HGCM82613A004352"
	if CheckDigitValid(badCheckDigit) {
		t.Errorf("expected %s to fail the check digit", badCheckDigit)
	}
	if err := ValidateVIN(badCheckDigit); err != nil {
		t.Errorf("a failing check digit must not make the VIN invalid: %v", err)
	}
}

func TestSlugify(t *testing.T) {
	tests := map[string]string{
		"BMW":               "bmw",
		"3 Series":          "3-series",
		"  Land Rover  ":    "land-rover",
		"Mercedes-Benz":     "mercedes-benz",
		"E90 / 330i":        "e90-330i",
		"!!!":               "",
		"":                  "",
	}
	for input, want := range tests {
		if got := Slugify(input); got != want {
			t.Errorf("Slugify(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestSuggestPlatformKey(t *testing.T) {
	year := int32(2007)
	tests := []struct {
		make, model string
		year        *int32
		want        string
	}{
		{"BMW", "3 Series", &year, "bmw-3-series"},
		{"Toyota", "Land Cruiser", nil, "toyota-land-cruiser"},
		{"", "", &year, "vehicle-2007"},
		{"Honda", "", nil, "honda"},
	}
	for _, tc := range tests {
		if got := SuggestPlatformKey(tc.make, tc.model, tc.year); got != tc.want {
			t.Errorf("SuggestPlatformKey(%q, %q) = %q, want %q", tc.make, tc.model, got, tc.want)
		}
	}
}
