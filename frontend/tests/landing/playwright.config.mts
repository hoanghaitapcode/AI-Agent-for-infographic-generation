import { defineConfig } from "@playwright/test";
import { browserUse, browserReporters } from "../browser-config";

export default defineConfig({
  testDir: ".",
  testMatch: "*.spec.ts",
  workers: 1,
  reporter: browserReporters("landing"),
  outputDir: "../../test-results/landing",
  use: {
    baseURL: process.env.LANDING_BASE_URL || "http://localhost:3000",
    ...browserUse,
  },
});
