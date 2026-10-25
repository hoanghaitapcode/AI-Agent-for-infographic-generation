import { defineConfig } from "@playwright/test";
import { browserUse, browserReporters } from "../browser-config";

export default defineConfig({
  testDir: ".",
  testMatch: "*.spec.ts",
  workers: 1,
  reporter: browserReporters("editor-r12"),
  outputDir: "../../test-results/editor-r12",
  use: {
    baseURL:
      process.env.EDITOR_R12_BASE_URL ||
      process.env.BROWSER_BASE_URL ||
      "http://localhost:3000",
    ...browserUse,
  },
});
