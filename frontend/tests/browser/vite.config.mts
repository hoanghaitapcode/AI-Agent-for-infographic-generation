import { fileURLToPath } from "node:url";
import { defineConfig } from "vite";

if (!process.env.TEST_API_URL) throw new Error("Launch via TestEditorBrowserIntegration to provide the test API.");
export default defineConfig({
  root: fileURLToPath(new URL(".", import.meta.url)),
  server: {
    host: "127.0.0.1", port: Number(process.env.TEST_WEB_PORT ?? 18081), strictPort: true,
    fs: { allow: [fileURLToPath(new URL("../..", import.meta.url))] },
    // Test-only proxy: model the trusted Next origin while Vite uses its isolated port.
    // Keep the production CSRF allowlist unchanged.
    proxy: { "/api": { target: process.env.TEST_API_URL, headers: { Origin: "http://localhost:3000" } } },
  },
});
