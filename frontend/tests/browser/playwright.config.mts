import { fileURLToPath } from "node:url";
import { defineConfig } from "@playwright/test";

const port = process.env.TEST_WEB_PORT ?? "18081";
export default defineConfig({
  testDir: ".", testMatch: "*.spec.ts", workers: 1, retries: 0, timeout: 45000,
  expect: { timeout: 10000 },
  outputDir: "../../test-results/browser",
  reporter: "list",
  use: {
    baseURL: `http://127.0.0.1:${port}`,
    channel: process.env.PLAYWRIGHT_CHANNEL || undefined,
    viewport: { width: 1280, height: 800 },
    screenshot: "only-on-failure", trace: "retain-on-failure",
  },
  webServer: {
    command: "node node_modules/vite/bin/vite.js --config tests/browser/vite.config.mts",
    cwd: fileURLToPath(new URL("../..", import.meta.url)),
    url: `http://127.0.0.1:${port}`, reuseExistingServer: false, timeout: 30000,
  },
});
