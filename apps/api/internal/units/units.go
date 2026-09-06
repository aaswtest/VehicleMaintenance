// Package units converts between what a user types and what the database
// stores.
//
// Canonical storage is metric and integral: distances in metres, money in minor
// currency units, quantities in thousandths. Every display conversion happens at
// the edge, so no rounding drift can accumulate in the database.
package units

import (
	"fmt"
	"math"
	"strings"
)

// MetersPerMile is exact: the international mile is defined as 1609.344 m.
const MetersPerMile = 1609.344

// MetersPerKilometer is exact.
const MetersPerKilometer = 1000.0

const (
	UnitKilometers = "km"
	UnitMiles      = "mi"
)

// ValidUnit reports whether u is a distance unit the API accepts.
func ValidUnit(u string) bool {
	switch u {
	case UnitKilometers, UnitMiles:
		return true
	}
	return false
}

// ToMeters converts a user-entered distance to canonical metres.
//
// Rounding to the nearest metre keeps whole-unit values round-tripping exactly:
// the error introduced is at most 0.5 m, far below half of either unit, so
// MetersToDistance(ToMeters(n)) == n for every whole n.
func ToMeters(value float64, unit string) (int64, error) {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, fmt.Errorf("distance must be a real number")
	}
	if value < 0 {
		return 0, fmt.Errorf("distance must not be negative")
	}

	var meters float64
	switch unit {
	case UnitKilometers:
		meters = value * MetersPerKilometer
	case UnitMiles:
		meters = value * MetersPerMile
	default:
		return 0, fmt.Errorf("unknown distance unit %q (want km or mi)", unit)
	}

	// Roughly twice the circumference of the Earth's orbit; anything larger is a
	// typo or an overflow attempt, not an odometer.
	const maxMeters = 1e15
	if meters > maxMeters {
		return 0, fmt.Errorf("distance is implausibly large")
	}
	return int64(math.Round(meters)), nil
}

// FromMeters converts canonical metres to the unit the account displays in.
func FromMeters(meters int64, unit string) float64 {
	switch unit {
	case UnitMiles:
		return float64(meters) / MetersPerMile
	default:
		return float64(meters) / MetersPerKilometer
	}
}

// FromMetersRounded is FromMeters rounded to a whole unit, which is how an
// odometer is displayed.
func FromMetersRounded(meters int64, unit string) int64 {
	return int64(math.Round(FromMeters(meters, unit)))
}

// NormalizeUnit maps loose user or client input onto a canonical unit string.
func NormalizeUnit(u string) string {
	switch strings.ToLower(strings.TrimSpace(u)) {
	case "mi", "mile", "miles", "imperial":
		return UnitMiles
	case "km", "kilometer", "kilometre", "kilometers", "kilometres", "metric":
		return UnitKilometers
	default:
		return ""
	}
}

// QuantityToMilli converts a part quantity (2.5 litres, 4 plugs) to thousandths.
func QuantityToMilli(q float64) (int64, error) {
	if math.IsNaN(q) || math.IsInf(q, 0) || q <= 0 {
		return 0, fmt.Errorf("quantity must be greater than zero")
	}
	if q > 1e9 {
		return 0, fmt.Errorf("quantity is implausibly large")
	}
	return int64(math.Round(q * 1000)), nil
}

// QuantityFromMilli is the inverse of QuantityToMilli.
func QuantityFromMilli(milli int64) float64 { return float64(milli) / 1000 }

// LineTotalCents is the authoritative part-line total, matching the SQL in
// RecomputeServiceRecordTotal so the optimistic figure the web app shows agrees
// with the stored one.
func LineTotalCents(unitCostCents, quantityMilli int64) int64 {
	return int64(math.Round(float64(unitCostCents) * float64(quantityMilli) / 1000))
}
