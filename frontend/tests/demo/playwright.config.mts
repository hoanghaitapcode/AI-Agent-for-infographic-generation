import { defineConfig } from "@playwright/test";
import { fileURLToPath } from "node:url";

export default defineConfig({
  testDir: ".", testMatch: "*.spec.ts", workers: 1, retries: 0,
  outputDir: "../../test-results/demo", reporter: "list",
  use: { baseURL: "http://127.0.0.1:18082", channel: process.env.PLAYWRIGHT_CHANNEL || "chrome", screenshot: "only-on-failure", trace: "retain-on-failure" },
  webServer: {
    command: "node node_modules/next/dist/bin/next start --hostname 127.0.0.1 --port 18082",
    cwd: fileURLToPath(new URL("../..", import.meta.url)),
    url: "http://127.0.0.1:18082", reuseExistingServer: false, timeout: 30000,
  },
});
