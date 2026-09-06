import { fromMetersRounded, type DistanceUnit } from "./units.ts";

/** Formatting helpers. Storage is canonical; everything here is presentation. */

export function formatDistance(
  meters: number,
  unit: DistanceUnit,
  locale = "en-US",
): string {
  const value = fromMetersRounded(meters, unit);
  return `${new Intl.NumberFormat(locale).format(value)} ${unit}`;
}

/** Money arrives as minor units, so 129900 with USD renders as $1,299.00. */
export function formatMoney(cents: number, currency = "USD", locale = "en-US"): string {
  return new Intl.NumberFormat(locale, {
    style: "currency",
    currency,
  }).format(cents / 100);
}

/**
 * Parse a money input into minor units.
 *
 * Accepts what people actually type — "1,299.50", "$1299.5", " 42 " — and
 * returns null rather than NaN so a caller must handle the failure.
 */
export function parseMoneyToCents(input: string): number | null {
  const cleaned = input.replace(/[^0-9.-]/g, "");
  if (cleaned === "" || cleaned === "-" || cleaned === ".") return null;
  const value = Number(cleaned);
  if (!Number.isFinite(value)) return null;
  return Math.round(value * 100);
}

/**
 * Format an API date (always YYYY-MM-DD) for display.
 *
 * Parsed as UTC deliberately: `new Date("2026-03-15")` is midnight UTC, which in
 * a negative offset renders as the 14th. Splitting the parts avoids that.
 */
export function formatDate(iso: string, locale = "en-US"): string {
  const parsed = parseApiDate(iso);
  if (!parsed) return "—";
  return new Intl.DateTimeFormat(locale, {
    year: "numeric",
    month: "short",
    day: "numeric",
    timeZone: "UTC",
  }).format(parsed);
}

export function parseApiDate(iso: string | null | undefined): Date | null {
  if (!iso) return null;
  const match = /^(\d{4})-(\d{2})-(\d{2})/.exec(iso);
  if (!match) return null;
  const [, year, month, day] = match;
  return new Date(Date.UTC(Number(year), Number(month) - 1, Number(day)));
}

/** Today in the API's date format, for prefilling date inputs. */
export function todayISO(): string {
  return new Date().toISOString().slice(0, 10);
}

/** "3 months ago", "in 2 weeks" — used for last-done and due hints. */
export function formatRelative(iso: string | null | undefined, locale = "en-US"): string {
  const date = parseApiDate(iso);
  if (!date) return "never";

  const days = Math.round((date.getTime() - Date.now()) / 86_400_000);
  const rtf = new Intl.RelativeTimeFormat(locale, { numeric: "auto" });

  const absolute = Math.abs(days);
  if (absolute < 31) return rtf.format(days, "day");
  if (absolute < 365) return rtf.format(Math.round(days / 30), "month");
  return rtf.format(Math.round(days / 365), "year");
}

/** Human label for a vehicle, falling back through the fields most likely set. */
export function vehicleLabel(vehicle: {
  nickname?: string;
  model_year?: number | null;
  make?: string;
  model?: string;
}): string {
  if (vehicle.nickname) return vehicle.nickname;
  const parts = [vehicle.model_year, vehicle.make, vehicle.model].filter(Boolean);
  return parts.length > 0 ? parts.join(" ") : "Untitled vehicle";
}
