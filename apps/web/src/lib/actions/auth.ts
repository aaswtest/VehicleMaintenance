"use server";

import { redirect } from "next/navigation";

import { toFormState, type FormState } from "@/lib/client";
import { anonymousClient, clearSession, readSession, writeSession } from "@/lib/session";

/**
 * `redirect()` signals by throwing, so it is always called after the try/catch
 * rather than inside it — otherwise the catch would swallow the navigation and
 * report it as a form error.
 */

function safeNext(raw: FormDataEntryValue | null): string {
  const value = typeof raw === "string" ? raw : "";
  // Only same-site paths: an attacker-supplied absolute URL here would turn the
  // sign-in form into an open redirect.
  return value.startsWith("/") && !value.startsWith("//") ? value : "/garage";
}

export async function signIn(_prev: FormState, formData: FormData): Promise<FormState> {
  const email = String(formData.get("email") ?? "");
  const password = String(formData.get("password") ?? "");
  const next = safeNext(formData.get("next"));

  try {
    const session = await anonymousClient().login(email, password);
    await writeSession(session);
  } catch (error) {
    return toFormState(error);
  }
  redirect(next);
}

export async function signUp(_prev: FormState, formData: FormData): Promise<FormState> {
  const email = String(formData.get("email") ?? "");
  const password = String(formData.get("password") ?? "");
  const displayName = String(formData.get("display_name") ?? "");
  // Sent always; the API ignores it unless GARAGE_SIGNUP_CODE is set.
  const signupCode = String(formData.get("signup_code") ?? "");

  try {
    const session = await anonymousClient().register(email, password, displayName, signupCode);
    await writeSession(session);
  } catch (error) {
    return toFormState(error);
  }
  redirect("/garage");
}

export async function signOut(): Promise<void> {
  const session = await readSession();
  if (session) {
    try {
      // Revoke server-side so the refresh token cannot be replayed, but never
      // let a failure here trap the user in a signed-in state.
      await anonymousClient().logout(session.refreshToken);
    } catch {
      // Ignored on purpose.
    }
  }
  await clearSession();
  redirect("/login");
}
