package units

import (
	"math"
	"testing"
)

// The claim that justifies storing distance in metres is that a whole-unit value
// survives the round trip. If this ever fails, an odometer will visibly drift by
// one unit every time a user opens and saves a form.
func TestWholeUnitRoundTrip(t *testing.T) {
	for _, unit := range []string{UnitKilometers, UnitMiles} {
		for _, value := range []float64{0, 1, 3, 7, 99, 1234, 100000, 250000, 999999} {
			meters, err := ToMeters(value, unit)
			if err != nil {
				t.Fatalf("ToMeters(%v, %s): %v", value, unit, err)
			}
			got := FromMetersRounded(meters, unit)
			if got != int64(value) {
				t.Errorf("%v %s round-tripped to %v (via %d m)", value, unit, got, meters)
			}
		}
	}
}

func TestToMetersExactConversions(t *testing.T) {
	tests := []struct {
		value float64
		unit  string
		want  int64
	}{
		{1, UnitKilometers, 1000},
		{10, UnitKilometers, 10000},
		{0, UnitMiles, 0},
		// 1609.344 m rounds to 1609.
		{1, UnitMiles, 1609},
		// 100000 mi is exactly 160934400 m, so no rounding occurs at all.
		{100000, UnitMiles, 160934400},
	}
	for _, tc := range tests {
		got, err := ToMeters(tc.value, tc.unit)
		if err != nil {
			t.Fatalf("ToMeters(%v, %s): %v", tc.value, tc.unit, err)
		}
		if got != tc.want {
			t.Errorf("ToMeters(%v, %s) = %d, want %d", tc.value, tc.unit, got, tc.want)
		}
	}
}

func TestToMetersRejectsBadInput(t *testing.T) {
	tests := []struct {
		name  string
		value float64
		unit  string
	}{
		{"negative", -1, UnitKilometers},
		{"NaN", math.NaN(), UnitKilometers},
		{"infinity", math.Inf(1), UnitKilometers},
		{"unknown unit", 10, "furlongs"},
		{"implausible", 1e18, UnitKilometers},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ToMeters(tc.value, tc.unit); err == nil {
				t.Errorf("expected an error for %s", tc.name)
			}
		})
	}
}

func TestNormalizeUnit(t *testing.T) {
	tests := map[string]string{
		"km":           UnitKilometers,
		"KM":           UnitKilometers,
		" Kilometres ": UnitKilometers,
		"metric":       UnitKilometers,
		"mi":           UnitMiles,
		"Miles":        UnitMiles,
		"imperial":     UnitMiles,
		"parsecs":      "",
		"":             "",
	}
	for input, want := range tests {
		if got := NormalizeUnit(input); got != want {
			t.Errorf("NormalizeUnit(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestQuantityRoundTrip(t *testing.T) {
	for _, q := range []float64{0.5, 1, 2.5, 4, 5.75, 12} {
		milli, err := QuantityToMilli(q)
		if err != nil {
			t.Fatalf("QuantityToMilli(%v): %v", q, err)
		}
		if got := QuantityFromMilli(milli); got != q {
			t.Errorf("quantity %v round-tripped to %v", q, got)
		}
	}
}

func TestQuantityRejectsNonPositive(t *testing.T) {
	for _, q := range []float64{0, -1, math.NaN()} {
		if _, err := QuantityToMilli(q); err == nil {
			t.Errorf("expected an error for quantity %v", q)
		}
	}
}

// LineTotalCents must agree with RecomputeServiceRecordTotal in SQL, or the
// optimistic total the web app shows will disagree with the stored one.
func TestLineTotalCents(t *testing.T) {
	tests := []struct {
		unitCost, quantityMilli, want int64
	}{
		{1000, 1000, 1000}, // 1 x $10.00
		{1000, 4000, 4000}, // 4 x $10.00
		{1299, 2500, 3248}, // 2.5 x $12.99 = $32.475, rounds to $32.48
		{0, 3000, 0},       // free part
		{999, 500, 500},    // 0.5 x $9.99 = $4.995, rounds to $5.00
	}
	for _, tc := range tests {
		if got := LineTotalCents(tc.unitCost, tc.quantityMilli); got != tc.want {
			t.Errorf("LineTotalCents(%d, %d) = %d, want %d",
				tc.unitCost, tc.quantityMilli, got, tc.want)
		}
	}
}
