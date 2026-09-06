/** @type {import('next').NextConfig} */
const nextConfig = {
  reactStrictMode: true,
  // The shared packages are published as TypeScript source rather than built
  // artefacts, so Next compiles them as part of the app.
  transpilePackages: ["@garage/core", "@garage/api"],
  // typedRoutes is deliberately off: sign-in redirects to a caller-supplied
  // `next` path, which is a runtime string no static route type can describe.
  // It is validated as a same-site path in the action instead.
};

export default nextConfig;
