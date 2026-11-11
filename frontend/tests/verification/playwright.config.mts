import { defineConfig } from "@playwright/test";
import { browserUse } from "../browser-config";

export default defineConfig({
  testDir: ".", testMatch: "*.probe.ts", workers: 1, reporter: "json",
  outputDir: "../../test-results/fixture-policy",
  use: {
    baseURL: process.env.BROWSER_BASE_URL || "http://127.0.0.1:18084",
    channel: browserUse.channel,
    serviceWorkers: "block",
  },
});
