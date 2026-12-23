const base = new URL("https://garage.invalid");
const fallback = "/garage";

// Only signed-in pages are valid return destinations. Reject ambiguous paths
// before parsing so a parser cannot silently normalize them into another URL.
export function safeNext(raw: FormDataEntryValue | null): string {
  if (typeof raw !== "string" || !raw.startsWith("/") || raw.startsWith("//")) return fallback;
  if (/[\\\u0000-\u001f\u007f]|%(?:0[0-9a-f]|1[0-9a-f]|7f|5c)/i.test(raw)) return fallback;
  const path = raw.split(/[?#]/, 1)[0];
  if (!/^\/(?:settings|garage(?:\/[a-zA-Z0-9_-]+)*)\/?$/.test(path)) return fallback;
  const target = new URL(raw, base);
  if (target.origin !== base.origin || target.pathname !== path) return fallback;
  return target.pathname + target.search + target.hash;
}
