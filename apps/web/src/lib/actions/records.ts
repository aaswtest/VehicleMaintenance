"use server";

import { revalidatePath } from "next/cache";
import { redirect } from "next/navigation";
import { quantityToMilli, toMeters, type DistanceUnit } from "@garage/core";

import { requireClient, toFormState, type FormState } from "@/lib/client";

function text(formData: FormData, field: string): string {
  return String(formData.get(field) ?? "").trim();
}

function metersFromForm(formData: FormData, field: string, unit: DistanceUnit): number | null {
  const raw = text(formData, field).replace(/,/g, "");
  if (raw === "") return null;
  const value = Number(raw);
  if (!Number.isFinite(value) || value < 0) return null;
  return toMeters(value, unit);
}

function centsFromForm(formData: FormData, field: string): number {
  const raw = text(formData, field).replace(/[^0-9.]/g, "");
  if (raw === "") return 0;
  const value = Number(raw);
  return Number.isFinite(value) ? Math.round(value * 100) : 0;
}

// --- maintenance items ---

export async function createMaintenanceItem(_prev: FormState, formData: FormData): Promise<FormState> {
  const vehicleId = text(formData, "vehicle_id");
  const unit = (text(formData, "unit") || "mi") as DistanceUnit;
  const client = await requireClient();

  const months = text(formData, "interval_months");
  const input: Record<string, unknown> = {
    service_def_id: text(formData, "service_def_id"),
    name: text(formData, "name"),
    interval_months: months === "" ? null : Number(months),
    interval_meters: metersFromForm(formData, "interval_distance", unit),
    severe_only: formData.get("severe_only") === "on",
    notes: text(formData, "notes"),
  };

  try {
    await client.createMaintenanceItem(vehicleId, input);
  } catch (error) {
    return toFormState(error);
  }

  revalidatePath(`/garage/${vehicleId}`);
  redirect(`/garage/${vehicleId}`);
}

export async function deleteMaintenanceItem(formData: FormData): Promise<void> {
  const vehicleId = String(formData.get("vehicle_id") ?? "");
  const client = await requireClient();
  await client.deleteMaintenanceItem(String(formData.get("item_id") ?? ""));
  revalidatePath(`/garage/${vehicleId}`);
}

// --- service records ---

/**
 * Part lines arrive as parallel indexed fields (part_description_0,
 * part_quantity_0, …) because the form lets the user add rows client-side
 * without a round trip. Blank descriptions are dropped rather than rejected, so
 * an untouched spare row costs nothing.
 */
function partLinesFromForm(formData: FormData): Array<Record<string, unknown>> {
  const lines: Array<Record<string, unknown>> = [];

  for (const [key] of formData.entries()) {
    const match = /^part_description_(\d+)$/.exec(key);
    if (!match) continue;

    const index = match[1];
    const description = String(formData.get(`part_description_${index}`) ?? "").trim();
    if (description === "") continue;

    const quantityRaw = String(formData.get(`part_quantity_${index}`) ?? "1").trim();
    const quantity = Number(quantityRaw === "" ? "1" : quantityRaw);

    lines.push({
      description,
      part_number: String(formData.get(`part_number_${index}`) ?? "").trim(),
      quantity_milli: Number.isFinite(quantity) && quantity > 0 ? quantityToMilli(quantity) : 1000,
      unit_cost_cents: centsFromForm(formData, `part_cost_${index}`),
      position: lines.length,
    });
  }

  return lines;
}

export async function createServiceRecord(_prev: FormState, formData: FormData): Promise<FormState> {
  const vehicleId = text(formData, "vehicle_id");
  const unit = (text(formData, "unit") || "mi") as DistanceUnit;
  const client = await requireClient();

  const input: Record<string, unknown> = {
    performed_on: text(formData, "performed_on"),
    odometer_meters: metersFromForm(formData, "odometer", unit),
    performed_by: text(formData, "performed_by"),
    vendor: text(formData, "vendor"),
    labor_cost_cents: centsFromForm(formData, "labor_cost"),
    notes: text(formData, "notes"),
    maint_item_ids: formData.getAll("maint_item_ids").map(String),
    part_lines: partLinesFromForm(formData),
    // A record entered by hand is being asserted as fact, so it is confirmed
    // immediately. Phase 3's parsed receipts will arrive as drafts instead.
    confirm: formData.get("save_as_draft") !== "on",
  };

  try {
    await client.createServiceRecord(vehicleId, input);
  } catch (error) {
    return toFormState(error);
  }

  revalidatePath(`/garage/${vehicleId}`);
  redirect(`/garage/${vehicleId}`);
}

export async function confirmServiceRecord(formData: FormData): Promise<void> {
  const vehicleId = String(formData.get("vehicle_id") ?? "");
  const client = await requireClient();
  await client.confirmServiceRecord(String(formData.get("record_id") ?? ""));
  revalidatePath(`/garage/${vehicleId}`);
}

export async function unconfirmServiceRecord(formData: FormData): Promise<void> {
  const vehicleId = String(formData.get("vehicle_id") ?? "");
  const client = await requireClient();
  await client.unconfirmServiceRecord(String(formData.get("record_id") ?? ""));
  revalidatePath(`/garage/${vehicleId}`);
}

export async function deleteServiceRecord(formData: FormData): Promise<void> {
  const vehicleId = String(formData.get("vehicle_id") ?? "");
  const client = await requireClient();
  await client.deleteServiceRecord(String(formData.get("record_id") ?? ""));
  revalidatePath(`/garage/${vehicleId}`);
}
