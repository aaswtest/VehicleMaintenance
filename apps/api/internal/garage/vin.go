package garage

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// NormalizeVIN upper-cases and strips separators people paste in from a
// registration document.
func NormalizeVIN(vin string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(strings.TrimSpace(vin)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ValidateVIN checks structure only: 17 characters from the ISO 3779 alphabet.
//
// The North American check digit is deliberately *not* enforced. This app is
// built for enthusiasts with imports, grey-market cars and pre-1981 vehicles
// whose VINs legitimately fail that check (§01), and rejecting them would be
// worse than accepting an occasional typo.
func ValidateVIN(vin string) error {
	if len(vin) != 17 {
		return fmt.Errorf("a VIN is 17 characters; got %d", len(vin))
	}
	for i, r := range vin {
		switch {
		case r >= '0' && r <= '9':
		case r >= 'A' && r <= 'Z':
			// I, O and Q are excluded from the VIN alphabet precisely because
			// they are confusable with 1 and 0.
			if r == 'I' || r == 'O' || r == 'Q' {
				return fmt.Errorf("a VIN never contains the letter %c (position %d) — it may be a 1 or a 0", r, i+1)
			}
		default:
			return fmt.Errorf("character %d of the VIN is not a letter or digit", i+1)
		}
	}
	return nil
}

// CheckDigitValid reports whether the VIN satisfies the North American check
// digit. Surfaced to the client as a hint next to the field, never as a rejection.
func CheckDigitValid(vin string) bool {
	if len(vin) != 17 {
		return false
	}
	weights := [17]int{8, 7, 6, 5, 4, 3, 2, 10, 0, 9, 8, 7, 6, 5, 4, 3, 2}
	transliterate := map[rune]int{
		'A': 1, 'B': 2, 'C': 3, 'D': 4, 'E': 5, 'F': 6, 'G': 7, 'H': 8,
		'J': 1, 'K': 2, 'L': 3, 'M': 4, 'N': 5, 'P': 7, 'R': 9,
		'S': 2, 'T': 3, 'U': 4, 'V': 5, 'W': 6, 'X': 7, 'Y': 8, 'Z': 9,
	}

	sum := 0
	for i, r := range vin {
		var value int
		switch {
		case r >= '0' && r <= '9':
			value = int(r - '0')
		default:
			v, ok := transliterate[r]
			if !ok {
				return false
			}
			value = v
		}
		sum += value * weights[i]
	}

	expected := sum % 11
	actual := string(vin[8])
	if expected == 10 {
		return actual == "X"
	}
	return actual == strconv.Itoa(expected)
}

// SuggestPlatformKey proposes the key a schedule pack will bind to from Phase 2.
//
// It is only a starting point. vPIC cannot tell us a chassis code, so an owner
// who knows their car is an E90 is expected to replace this with "bmw-e90" —
// which is exactly why platform_key is a free-text column the user can edit
// rather than something derived on read.
func SuggestPlatformKey(make, model string, year *int32) string {
	parts := []string{Slugify(make), Slugify(model)}
	var kept []string
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}
	if len(kept) == 0 && year != nil {
		return fmt.Sprintf("vehicle-%d", *year)
	}
	return strings.Join(kept, "-")
}

// Slugify reduces a string to lower-case alphanumerics joined by single hyphens.
func Slugify(s string) string {
	var b strings.Builder
	lastHyphen := true // leading hyphens are suppressed
	for _, r := range strings.ToLower(s) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
			lastHyphen = false
		case !lastHyphen:
			b.WriteRune('-')
			lastHyphen = true
		}
	}
	return strings.Trim(b.String(), "-")
}
