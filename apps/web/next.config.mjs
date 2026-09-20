/**
 * Hosts allowed to reach the dev server cross-origin.
 *
 * Next 15 flags dev requests whose Host is not the one it was started on, which
 * is exactly what happens when a phone opens http://192.168.1.20:3000. `make lan`
 * sets this to the detected address; it is empty (and therefore inert) otherwise,
 * so a normal localhost session is unaffected. Dev-only — `next start` ignores it.
 */
const devOrigins = (process.env.GARAGE_DEV_ORIGINS ?? "")
  .split(",")
  .map((origin) => origin.trim())
  .filter(Boolean);

/** @type {import('next').NextConfig} */
const nextConfig = {
  reactStrictMode: true,
  // The shared packages are published as TypeScript source rather than built
  // artefacts, so Next compiles them as part of the app.
  transpilePackages: ["@garage/core", "@garage/api"],
  // typedRoutes is deliberately off: sign-in redirects to a caller-supplied
  // `next` path, which is a runtime string no static route type can describe.
  // It is validated as a same-site path in the action instead.
  ...(devOrigins.length > 0 ? { allowedDevOrigins: devOrigins } : {}),
};

export default nextConfig;
