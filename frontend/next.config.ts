import type { NextConfig } from "next";
import createNextIntlPlugin from "next-intl/plugin";
import { installWindowsRouteGuard } from "./dev/windows-routes";

if (process.platform === "win32" && process.env.__NEXT_DEV_SERVER === "1" && process.env.NODE_ENV === "development") {
  installWindowsRouteGuard(process.cwd());
}

// Fail fast so a public backend URL never reaches the client bundle or rewrite.
const legacyPublicApiUrl = process.env.NEXT_PUBLIC_API_URL;
if (legacyPublicApiUrl && legacyPublicApiUrl.trim()) {
  throw new Error(
    "NEXT_PUBLIC_API_URL must not be set. Browser clients use same-origin /api/* and Next rewrites to API_INTERNAL_URL. " +
      "Remove NEXT_PUBLIC_API_URL and set API_INTERNAL_URL on the server/build deployment lifecycle instead.",
  );
}

const nextConfig: NextConfig = {
  // Native local-agent turns can run for up to 15 minutes (ordinary Go routes retain their own deadlines).
  experimental: { proxyTimeout: 16 * 60 * 1000, proxyClientMaxBodySize: '16mb' },
  async rewrites() {
    return [{ source: "/api/:path*", destination: `${process.env.API_INTERNAL_URL ?? "http://127.0.0.1:18080"}/api/:path*` }];
  },
};

export default createNextIntlPlugin()(nextConfig);
