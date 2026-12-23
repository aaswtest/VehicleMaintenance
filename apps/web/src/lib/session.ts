import "server-only";

import { clientAddressHeaders } from "./proxy";
import { cookies, headers } from "next/headers";
import { GarageClient } from "@garage/api";
import type { Session } from "@garage/core";

/**
 * Session handling.
 *
 * The whole session — access token, refresh token and their expiries — lives in
 * one httpOnly cookie on the web app's own origin. The browser never sees the
 * API's tokens in JavaScript, and never calls the API directly, so there is no
 * cross-site cookie or CORS problem to solve (§11).
 */

export const SESSION_COOKIE = "garage_session";

/** Refresh this far before expiry so a request never races the deadline. */
export const REFRESH_MARGIN_MS = 2 * 60 * 1000;

export interface StoredSession {
  accessToken: string;
  accessTokenExpiresAt: string;
  refreshToken: string;
  refreshTokenExpiresAt: string;
}

export function apiBaseUrl(): string {
  return process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8081";
}

/** A client with no credentials, for the sign-in and registration calls. */
export function anonymousClient(): GarageClient {
  return new GarageClient({
    baseUrl: apiBaseUrl(),
    fetch: async (url, init) => {
      const outbound = new Headers(init?.headers);
      for (const [key, value] of Object.entries(clientAddressHeaders(await headers()))) {
        outbound.set(key, value);
      }
      return fetch(url, { ...init, headers: outbound });
    },
  });
}

export function toStoredSession(session: Session): StoredSession {
  return {
    accessToken: session.access_token,
    accessTokenExpiresAt: session.access_token_expires_at,
    refreshToken: session.refresh_token,
    refreshTokenExpiresAt: session.refresh_token_expires_at,
  };
}

export function serializeSession(session: StoredSession): string {
  return JSON.stringify(session);
}

export function parseSession(raw: string | undefined): StoredSession | null {
  if (!raw) return null;
  try {
    const parsed = JSON.parse(raw) as Partial<StoredSession>;
    if (!parsed.accessToken || !parsed.refreshToken) return null;
    return parsed as StoredSession;
  } catch {
    // A malformed cookie is treated as no session rather than an error page.
    return null;
  }
}

/**
 * Whether to mark the session cookie `Secure`.
 *
 * Deriving this from NODE_ENV alone breaks local network testing. A production
 * build served over plain http:// to a phone would set `Secure`, the browser
 * would discard the cookie, and sign-in would silently loop back to the form
 * with no error anywhere. Browsers exempt `http://localhost` from that rule but
 * *not* `http://192.168.x.x`, so the failure only appears once you leave the dev
 * machine — the worst kind of bug to meet for the first time on a phone.
 *
 * GARAGE_COOKIE_SECURE makes the choice explicit and still defaults to on in
 * production, so a real HTTPS deployment is unaffected.
 */
function cookieSecure(): boolean {
  const configured = process.env.GARAGE_COOKIE_SECURE;
  if (configured) return configured === "true";
  return process.env.NODE_ENV === "production";
}

export function cookieOptions(expiresAt: string) {
  return {
    httpOnly: true,
    sameSite: "lax" as const,
    secure: cookieSecure(),
    path: "/",
    expires: new Date(expiresAt),
  };
}

/** Reads the current session from the request cookies. */
export async function readSession(): Promise<StoredSession | null> {
  const store = await cookies();
  return parseSession(store.get(SESSION_COOKIE)?.value);
}

/** Writes the session cookie. Only valid inside a Server Action or Route Handler. */
export async function writeSession(session: Session): Promise<void> {
  const stored = toStoredSession(session);
  const store = await cookies();
  store.set(
    SESSION_COOKIE,
    serializeSession(stored),
    cookieOptions(stored.refreshTokenExpiresAt),
  );
}

export async function clearSession(): Promise<void> {
  const store = await cookies();
  store.delete(SESSION_COOKIE);
}

export function isExpired(isoTimestamp: string, marginMs = 0): boolean {
  return new Date(isoTimestamp).getTime() - marginMs <= Date.now();
}
