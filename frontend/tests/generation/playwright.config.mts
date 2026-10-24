import { defineConfig } from "@playwright/test";
import { browserUse, browserReporters } from "../browser-config";

export default defineConfig({
  testDir: ".", testMatch: "*.spec.ts", workers: 1, reporter: browserReporters("generation"),
  outputDir: "../../test-results/generation",
  use: { baseURL: process.env.GENERATION_BASE_URL || "http://localhost:3000", ...browserUse },
});
