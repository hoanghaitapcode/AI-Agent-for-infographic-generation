import { defineConfig } from "@playwright/test";
import { browserUse, browserReporters } from "../browser-config";

export default defineConfig({
  testDir: ".", testMatch: "*.spec.ts", workers: 1, reporter: browserReporters("auth"),
  outputDir: "../../test-results/auth",
  use: {
    baseURL: process.env.AUTH_BASE_URL || "http://localhost:3000",
    ...browserUse,
  },
});
