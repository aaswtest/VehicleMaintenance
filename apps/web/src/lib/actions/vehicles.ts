"use server";

import { revalidatePath } from "next/cache";
import { redirect } from "next/navigation";
import { toMeters, type DistanceUnit } from "@garage/core";

import { requireClient, toFormState, type FormState } from "@/lib/client";

/**
 * Forms collect distances in the account's display unit; the API only accepts
 * canonical metres. Conversion happens here, once, on the way in.
 */
function metersFromForm(formData: FormData, field: string, unit: DistanceUnit): number | null {
  const raw = String(formData.get(field) ?? "").trim();
  if (raw === "") return null;
  const value = Number(raw.replace(/,/g, ""));
  if (!Number.isFinite(value) || value < 0) return null;
  return toMeters(value, unit);
}

function text(formData: FormData, field: string): string {
  return String(formData.get(field) ?? "").trim();
}

function optionalInt(formData: FormData, field: string): number | null {
  const raw = text(formData, field);
  if (raw === "") return null;
  const value = Number(raw);
  return Number.isInteger(value) ? value : null;
}

function centsFromForm(formData: FormData, field: string): number | null {
  const raw = text(formData, field).replace(/[^0-9.]/g, "");
  if (raw === "") return null;
  const value = Number(raw);
  return Number.isFinite(value) ? Math.round(value * 100) : null;
}

export async function createVehicle(_prev: FormState, formData: FormData): Promise<FormState> {
  const unit = (text(formData, "unit") || "mi") as DistanceUnit;
  const client = await requireClient();

  const vin = text(formData, "vin");
  const input: Record<string, unknown> = {
    nickname: text(formData, "nickname"),
    vin: vin === "" ? null : vin,
    platform_key: text(formData, "platform_key"),
    make: text(formData, "make"),
    model: text(formData, "model"),
    model_year: optionalInt(formData, "model_year"),
    trim: text(formData, "trim"),
    engine: text(formData, "engine"),
    plate: text(formData, "plate"),
    tire_size: text(formData, "tire_size"),
    duty_cycle: text(formData, "duty_cycle") || "normal",
    notes: text(formData, "notes"),
    purchase_date: text(formData, "purchase_date") || null,
    purchase_price_cents: centsFromForm(formData, "purchase_price"),
    initial_odometer_meters: metersFromForm(formData, "odometer", unit),
  };

  let vehicleId: string;
  try {
    const vehicle = await client.createVehicle(input);
    vehicleId = vehicle.id;
  } catch (error) {
    return toFormState(error);
  }

  revalidatePath("/garage");
  redirect(`/garage/${vehicleId}`);
}

export async function updateVehicle(_prev: FormState, formData: FormData): Promise<FormState> {
  const vehicleId = text(formData, "vehicle_id");
  const client = await requireClient();

  const vin = text(formData, "vin");
  const patch: Record<string, unknown> = {
    nickname: text(formData, "nickname"),
    // An empty string clears the VIN; the API treats that as an explicit unset.
    vin: vin === "" ? "" : vin,
    platform_key: text(formData, "platform_key"),
    make: text(formData, "make"),
    model: text(formData, "model"),
    model_year: optionalInt(formData, "model_year"),
    trim: text(formData, "trim"),
    engine: text(formData, "engine"),
    plate: text(formData, "plate"),
    tire_size: text(formData, "tire_size"),
    duty_cycle: text(formData, "duty_cycle"),
    status: text(formData, "status"),
    notes: text(formData, "notes"),
  };

  try {
    await client.updateVehicle(vehicleId, patch);
  } catch (error) {
    return toFormState(error);
  }

  revalidatePath(`/garage/${vehicleId}`);
  revalidatePath("/garage");
  return { error: undefined };
}

export async function deleteVehicle(formData: FormData): Promise<void> {
  const vehicleId = String(formData.get("vehicle_id") ?? "");
  const client = await requireClient();
  await client.deleteVehicle(vehicleId);

  revalidatePath("/garage");
  redirect("/garage");
}

export async function addOdometerReading(_prev: FormState, formData: FormData): Promise<FormState> {
  const vehicleId = text(formData, "vehicle_id");
  const unit = (text(formData, "unit") || "mi") as DistanceUnit;
  const meters = metersFromForm(formData, "odometer", unit);

  if (meters === null) {
    return { fields: { odometer: "Enter a mileage." } };
  }

  const client = await requireClient();
  try {
    await client.addOdometerReading(vehicleId, {
      odometer_meters: meters,
      recorded_on: text(formData, "recorded_on") || undefined,
      note: text(formData, "note"),
    });
  } catch (error) {
    return toFormState(error);
  }

  revalidatePath(`/garage/${vehicleId}`);
  revalidatePath("/garage");
  return {};
}

export async function deleteOdometerReading(formData: FormData): Promise<void> {
  const client = await requireClient();
  await client.deleteOdometerReading(String(formData.get("reading_id") ?? ""));
  revalidatePath(`/garage/${String(formData.get("vehicle_id") ?? "")}`);
}

/** Called by the add-vehicle form to prefill from a VIN. */
export async function decodeVin(
  _prev: FormState & { result?: unknown },
  formData: FormData,
): Promise<FormState & { result?: unknown }> {
  const vin = text(formData, "vin");
  if (vin === "") return { fields: { vin: "Enter a VIN first." } };

  const client = await requireClient();
  try {
    const result = await client.decodeVin(vin);
    return { result };
  } catch (error) {
    return toFormState(error);
  }
}
