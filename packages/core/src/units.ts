/**
 * Unit conversion, mirroring apps/api/internal/units.
 *
 * The API speaks canonical units only — metres, minor currency units,
 * thousandths of a quantity — so every conversion for display happens here.
 * These functions must agree exactly with the Go implementation; the shared
 * cases live in units.test.ts and are the same numbers the Go test asserts.
 */

/** The international mile is defined as exactly 1609.344 m. */
export const METERS_PER_MILE = 1609.344;
export const METERS_PER_KILOMETER = 1000;

export type DistanceUnit = "km" | "mi";

/**
 * Convert a user-entered distance to canonical metres.
 *
 * Rounding to the nearest metre keeps whole-unit values round-tripping exactly:
 * the error is at most 0.5 m, far below half of either unit.
 */
export function toMeters(value: number, unit: DistanceUnit): number {
  if (!Number.isFinite(value) || value < 0) {
    throw new RangeError("distance must be a non-negative number");
  }
  const factor = unit === "mi" ? METERS_PER_MILE : METERS_PER_KILOMETER;
  return Math.round(value * factor);
}

export function fromMeters(meters: number, unit: DistanceUnit): number {
  const factor = unit === "mi" ? METERS_PER_MILE : METERS_PER_KILOMETER;
  return meters / factor;
}

/** Whole-unit distance, which is how an odometer is displayed. */
export function fromMetersRounded(meters: number, unit: DistanceUnit): number {
  return Math.round(fromMeters(meters, unit));
}

export function normalizeUnit(input: string): DistanceUnit | null {
  switch (input.trim().toLowerCase()) {
    case "mi":
    case "mile":
    case "miles":
    case "imperial":
      return "mi";
    case "km":
    case "kilometer":
    case "kilometre":
    case "kilometers":
    case "kilometres":
    case "metric":
      return "km";
    default:
      return null;
  }
}

/** Quantities are stored in thousandths, so 2.5 litres of oil is 2500. */
export function quantityToMilli(quantity: number): number {
  if (!Number.isFinite(quantity) || quantity <= 0) {
    throw new RangeError("quantity must be greater than zero");
  }
  return Math.round(quantity * 1000);
}

export function quantityFromMilli(milli: number): number {
  return milli / 1000;
}

/**
 * The authoritative part-line total, matching RecomputeServiceRecordTotal in
 * SQL so the optimistic figure shown while typing agrees with the stored one.
 */
export function lineTotalCents(unitCostCents: number, quantityMilli: number): number {
  return Math.round((unitCostCents * quantityMilli) / 1000);
}
