import "server-only";

import { redirect } from "next/navigation";
import { ApiError, GarageClient } from "@garage/api";
import type { Account } from "@garage/core";

import { apiBaseUrl, isExpired, readSession } from "./session";

/**
 * Server-side API access for pages and actions.
 *
 * Token refresh happens in middleware, which is the only place that can both
 * read the incoming cookie and write a new one on the way out. By the time a
 * page renders, the access token is either fresh or the request was already
 * bounced to /login — so these helpers stay simple.
 */

/** A client for the signed-in account, or null when there is no usable session. */
export async function optionalClient(): Promise<GarageClient | null> {
  const session = await readSession();
  if (!session) return null;
  if (isExpired(session.accessTokenExpiresAt)) return null;
  return new GarageClient({ baseUrl: apiBaseUrl(), accessToken: session.accessToken });
}

/** A client for the signed-in account, redirecting to sign-in when absent. */
export async function requireClient(): Promise<GarageClient> {
  const client = await optionalClient();
  if (!client) redirect("/login");
  return client;
}

/** The signed-in account, redirecting to sign-in when absent. */
export async function requireAccount(): Promise<{ client: GarageClient; account: Account }> {
  const client = await requireClient();
  try {
    const account = await client.me();
    return { client, account };
  } catch (error) {
    if (error instanceof ApiError && error.isUnauthenticated) redirect("/login");
    throw error;
  }
}

/**
 * Normalises a thrown ApiError into the shape a form renders.
 *
 * Field-level messages come straight from the API so the wording a user sees is
 * decided in one place rather than duplicated per form.
 */
export interface FormState {
  error?: string;
  fields?: Record<string, string>;
}

export function toFormState(error: unknown): FormState {
  if (error instanceof ApiError) {
    if (Object.keys(error.fields).length > 0) {
      return { error: error.message, fields: error.fields };
    }
    return { error: error.message };
  }
  if (error instanceof Error) return { error: error.message };
  return { error: "Something went wrong." };
}
