"use server";

import { revalidatePath } from "next/cache";
import { redirect } from "next/navigation";
import { normalizeUnit } from "@garage/core";

import { requireClient, toFormState, type FormState } from "@/lib/client";

export async function updateProfile(_prev: FormState, formData: FormData): Promise<FormState> {
  const client = await requireClient();

  const unit = normalizeUnit(String(formData.get("distance_unit") ?? ""));
  const patch: Record<string, unknown> = {
    display_name: String(formData.get("display_name") ?? "").trim(),
    currency: String(formData.get("currency") ?? "USD").trim().toUpperCase(),
  };
  if (unit) patch.distance_unit = unit;

  try {
    await client.updateProfile(patch);
  } catch (error) {
    return toFormState(error);
  }

  // Units and currency change how every page renders, so the whole tree is
  // revalidated rather than just this one.
  revalidatePath("/", "layout");
  return {};
}

export async function startCheckout(): Promise<void> {
  const client = await requireClient();
  const session = await client.startCheckout();

  // The stub path has already unlocked the account and points back at settings;
  // the real path is an external Stripe URL.
  revalidatePath("/", "layout");
  redirect(session.url);
}
