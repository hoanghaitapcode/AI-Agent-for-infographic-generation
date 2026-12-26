import { defineConfig } from "@playwright/test";
import { browserUse, browserReporters } from "../browser-config";

const liveStudio = process.env.CONTENT_V2_E2E === "1";

export default defineConfig({
  testDir: ".", testMatch: "*.spec.ts", reporter: browserReporters("generation"),
  // The live Studio suite needs its own Go API and PostgreSQL, outside the HTTP fixtures.
  testIgnore: liveStudio ? [] : ["**/content-v2-live.spec.ts"],
  workers: liveStudio ? 1 : 2,
  outputDir: "../../test-results/generation",
  use: { baseURL: process.env.GENERATION_BASE_URL || "http://localhost:3000", ...browserUse },
});
