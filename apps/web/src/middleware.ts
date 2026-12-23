import { clientAddressHeaders } from "@/lib/proxy";
import { NextResponse, type NextRequest } from "next/server";

import {
  REFRESH_MARGIN_MS,
  SESSION_COOKIE,
  cookieOptions,
  parseSession,
  serializeSession,
  toStoredSession,
} from "@/lib/session";

/**
 * Keeps the access token fresh and guards the signed-in routes.
 *
 * Middleware is the only place in the App Router that can read the incoming
 * cookie and set a new one on the response, so token rotation lives here rather
 * than being attempted during render.
 */

const PUBLIC_PATHS = ["/login", "/register"];

function isPublic(pathname: string): boolean {
  return PUBLIC_PATHS.some((path) => pathname === path || pathname.startsWith(`${path}/`));
}

export async function middleware(request: NextRequest) {
  const { pathname } = request.nextUrl;
  const session = parseSession(request.cookies.get(SESSION_COOKIE)?.value);

  if (!session) {
    if (isPublic(pathname)) return NextResponse.next();
    return redirectToLogin(request);
  }

  // The refresh token itself has expired: nothing left to rotate with.
  if (new Date(session.refreshTokenExpiresAt).getTime() <= Date.now()) {
    const response = isPublic(pathname) ? NextResponse.next() : redirectToLogin(request);
    response.cookies.delete(SESSION_COOKIE);
    return response;
  }

  const accessValid =
    new Date(session.accessTokenExpiresAt).getTime() - REFRESH_MARGIN_MS > Date.now();

  if (accessValid) {
    // Already signed in; keep them out of the sign-in pages.
    if (isPublic(pathname)) {
      return NextResponse.redirect(new URL("/garage", request.url));
    }
    return NextResponse.next();
  }

  // Rotate. A failure here means the token was revoked or replayed, so the only
  // safe response is to drop the session and ask for a fresh sign-in.
  const baseUrl = process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8081";
  try {
    const apiResponse = await fetch(`${baseUrl}/v1/auth/refresh`, {
      method: "POST",
      headers: { "Content-Type": "application/json", ...clientAddressHeaders(request.headers) },
      body: JSON.stringify({ refresh_token: session.refreshToken }),
      cache: "no-store",
    });

    // A temporary throttle does not invalidate the refresh token.
    if (apiResponse.status === 429) {
      return new NextResponse("Too many requests. Please try again later.", {
        status: 429,
        headers: { "Retry-After": apiResponse.headers.get("Retry-After") ?? "60" },
      });
    }
    if (!apiResponse.ok) throw new Error(`refresh returned ${apiResponse.status}`);

    const refreshed = toStoredSession(await apiResponse.json());
    const response = isPublic(pathname)
      ? NextResponse.redirect(new URL("/garage", request.url))
      : NextResponse.next();

    response.cookies.set(
      SESSION_COOKIE,
      serializeSession(refreshed),
      cookieOptions(refreshed.refreshTokenExpiresAt),
    );
    return response;
  } catch {
    const response = isPublic(pathname) ? NextResponse.next() : redirectToLogin(request);
    response.cookies.delete(SESSION_COOKIE);
    return response;
  }
}

function redirectToLogin(request: NextRequest) {
  const url = new URL("/login", request.url);
  // Preserve where they were going so sign-in can return them to it.
  const target = request.nextUrl.pathname + request.nextUrl.search;
  if (target && target !== "/") url.searchParams.set("next", target);
  return NextResponse.redirect(url);
}

export const config = {
  // Everything except Next's own assets and the favicon.
  matcher: ["/((?!_next/static|_next/image|favicon.ico|.*\\.svg$).*)"],
};
