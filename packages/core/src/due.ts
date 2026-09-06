import type { MaintItem } from "./types.ts";
import { parseApiDate } from "./format.ts";

/**
 * Simple due arithmetic for Phase 1.
 *
 * This is deliberately NOT the projection engine. It answers "when does the
 * interval elapse" by adding the interval to the last completion — plain
 * arithmetic on values the user entered. Estimating a daily distance from
 * odometer history, and turning that into a life percentage and a predicted
 * date, is Phase 2's job and is authored in Go first (§05).
 */

export type DueLevel = "unknown" | "ok" | "soon" | "due" | "overdue";

export interface DueStatus {
  level: DueLevel;
  /** Calendar date the time interval elapses, if one is set and the item has been done. */
  dueOn: string | null;
  /** Odometer reading the distance interval elapses at, in metres. */
  dueAtMeters: number | null;
  /** Negative once overdue. */
  daysRemaining: number | null;
  metersRemaining: number | null;
  label: string;
}

/** Within this fraction of the interval remaining, an item reads as "soon". */
const SOON_FRACTION = 0.15;

export function dueStatus(item: MaintItem, currentOdometerMeters: number): DueStatus {
  const lastDone = parseApiDate(item.last_done_on);

  if (!lastDone && item.last_done_meters === null) {
    return {
      level: "unknown",
      dueOn: null,
      dueAtMeters: null,
      daysRemaining: null,
      metersRemaining: null,
      label: "Never recorded",
    };
  }

  let dueOn: string | null = null;
  let daysRemaining: number | null = null;
  if (item.interval_months !== null && lastDone) {
    const due = new Date(lastDone);
    due.setUTCMonth(due.getUTCMonth() + item.interval_months);
    dueOn = due.toISOString().slice(0, 10);
    daysRemaining = Math.round((due.getTime() - Date.now()) / 86_400_000);
  }

  let dueAtMeters: number | null = null;
  let metersRemaining: number | null = null;
  if (item.interval_meters !== null && item.last_done_meters !== null) {
    dueAtMeters = item.last_done_meters + item.interval_meters;
    metersRemaining = dueAtMeters - currentOdometerMeters;
  }

  // A dual-interval item is due when *either* half elapses — whichever comes
  // first is what the manual means.
  const timeFraction =
    daysRemaining !== null && item.interval_months
      ? daysRemaining / (item.interval_months * 30.44)
      : null;
  const distanceFraction =
    metersRemaining !== null && item.interval_meters ? metersRemaining / item.interval_meters : null;

  const fractions = [timeFraction, distanceFraction].filter(
    (value): value is number => value !== null,
  );

  if (fractions.length === 0) {
    return {
      level: "unknown",
      dueOn,
      dueAtMeters,
      daysRemaining,
      metersRemaining,
      label: "Not enough information",
    };
  }

  const remaining = Math.min(...fractions);
  let level: DueLevel;
  if (remaining < 0) level = "overdue";
  else if (remaining === 0) level = "due";
  else if (remaining <= SOON_FRACTION) level = "soon";
  else level = "ok";

  return {
    level,
    dueOn,
    dueAtMeters,
    daysRemaining,
    metersRemaining,
    label: describe(level, daysRemaining, metersRemaining),
  };
}

function describe(
  level: DueLevel,
  daysRemaining: number | null,
  metersRemaining: number | null,
): string {
  if (level === "overdue") {
    const byDays = daysRemaining !== null && daysRemaining < 0 ? `${Math.abs(daysRemaining)} days` : null;
    const byDistance =
      metersRemaining !== null && metersRemaining < 0
        ? `${Math.round(Math.abs(metersRemaining) / 1000)} km`
        : null;
    const by = [byDays, byDistance].filter(Boolean).join(" and ");
    return by ? `Overdue by ${by}` : "Overdue";
  }
  if (level === "due") return "Due now";
  if (level === "soon") return "Due soon";
  return "In good shape";
}

export function dueLevelClass(level: DueLevel): string {
  switch (level) {
    case "overdue":
      return "pill pill-crit";
    case "due":
    case "soon":
      return "pill pill-warn";
    case "ok":
      return "pill pill-good";
    default:
      return "pill";
  }
}
