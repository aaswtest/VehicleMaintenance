import assert from "node:assert/strict";
import { test } from "node:test";

import { lineTotalCents, quantityToMilli, toMeters, fromMetersRounded, normalizeUnit } from "./units.ts";

/**
 * These are the same cases apps/api/internal/units/units_test.go asserts.
 *
 * Phase 2 formalises this as a checked-in golden-vector file shared by the Go
 * projection engine and its TypeScript port (§05). Until then, keeping the two
 * unit suites literally in step is what stops the web app's optimistic numbers
 * from drifting away from the stored ones.
 */

test("whole units survive the round trip", () => {
  for (const unit of ["km", "mi"] as const) {
    for (const value of [0, 1, 3, 7, 99, 1234, 100_000, 250_000, 999_999]) {
      const meters = toMeters(value, unit);
      assert.equal(fromMetersRounded(meters, unit), value, `${value} ${unit} via ${meters} m`);
    }
  }
});

test("exact conversions match the Go implementation", () => {
  assert.equal(toMeters(1, "km"), 1000);
  assert.equal(toMeters(10, "km"), 10_000);
  assert.equal(toMeters(0, "mi"), 0);
  // 1609.344 rounds to 1609.
  assert.equal(toMeters(1, "mi"), 1609);
  // 100,000 mi is exactly 160,934,400 m — no rounding at all.
  assert.equal(toMeters(100_000, "mi"), 160_934_400);
});

test("bad distances are rejected rather than coerced", () => {
  assert.throws(() => toMeters(-1, "km"));
  assert.throws(() => toMeters(Number.NaN, "km"));
  assert.throws(() => toMeters(Number.POSITIVE_INFINITY, "km"));
});

test("unit normalisation accepts what people type", () => {
  assert.equal(normalizeUnit("KM"), "km");
  assert.equal(normalizeUnit(" Kilometres "), "km");
  assert.equal(normalizeUnit("Miles"), "mi");
  assert.equal(normalizeUnit("imperial"), "mi");
  assert.equal(normalizeUnit("parsecs"), null);
});

test("part line totals match the SQL rounding", () => {
  assert.equal(lineTotalCents(1000, 1000), 1000); // 1 x $10.00
  assert.equal(lineTotalCents(1000, 4000), 4000); // 4 x $10.00
  assert.equal(lineTotalCents(1299, 2500), 3248); // 2.5 x $12.99 = $32.475
  assert.equal(lineTotalCents(0, 3000), 0);
  assert.equal(lineTotalCents(999, 500), 500); // 0.5 x $9.99 = $4.995
});

test("quantities round trip through thousandths", () => {
  for (const q of [0.5, 1, 2.5, 4, 5.75, 12]) {
    assert.equal(quantityToMilli(q) / 1000, q);
  }
  assert.throws(() => quantityToMilli(0));
  assert.throws(() => quantityToMilli(-1));
});
