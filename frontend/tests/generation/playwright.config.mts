import { defineConfig } from "@playwright/test";

export default defineConfig({
  testDir: ".", testMatch: "*.spec.ts", workers: 1, reporter: "list",
  outputDir: "../../test-results/generation",
  use: { baseURL: process.env.GENERATION_BASE_URL || "http://localhost:3000", channel: "chrome", screenshot: "only-on-failure" },
});
