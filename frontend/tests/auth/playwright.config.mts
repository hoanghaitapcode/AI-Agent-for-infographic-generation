import { defineConfig } from "@playwright/test";

export default defineConfig({
  testDir: ".", testMatch: "*.spec.ts", workers: 1, reporter: "list",
  outputDir: "../../test-results/auth",
  use: {
    baseURL: process.env.AUTH_BASE_URL || "http://localhost:3000",
    channel: process.env.PLAYWRIGHT_CHANNEL || "chrome",
    screenshot: "only-on-failure", trace: "retain-on-failure",
  },
});
