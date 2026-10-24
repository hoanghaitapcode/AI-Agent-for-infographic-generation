import type { ReporterDescription } from "@playwright/test";
import { resolve } from "node:path";

export const browserUse = {
  channel: process.env.PLAYWRIGHT_CHANNEL || (process.env.CI ? undefined : "chrome"),
  screenshot: "only-on-failure" as const,
  trace: "retain-on-failure" as const,
  serviceWorkers: "block" as const,
};

export function browserReporters(suite: string): ReporterDescription[] {
  const directory = process.env.BROWSER_REPORT_DIR || resolve(process.cwd(), "test-results/verification/browser-suites");
  return [["list"], ["json", { outputFile: resolve(directory, `${suite}.json`) }]];
}
