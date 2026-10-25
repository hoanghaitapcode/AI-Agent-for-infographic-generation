import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { spawnSync } from "node:child_process";

const root = fileURLToPath(new URL("../../", import.meta.url));
const reportDirectory = resolve(root, "test-results/verification/image-generation");
const browserReport = resolve(reportDirectory, "generation.json");
const serverReport = resolve(reportDirectory, "production-server.json");
const port = process.env.IMAGE_GENERATION_E2E_PORT || "18286";
mkdirSync(reportDirectory, { recursive: true });

process.stdout.write(`Scope: image generation only\n` +
  `- refine prompt and undo\n` +
  `- enqueue one image and render the authenticated preview\n` +
  `- download, cancel confirmation, confirm apply, and reload\n` +
  `- preserve the prompt and preview after apply conflict\n` +
  `- recover a failed job read with GET only\n` +
  `- verify VI/EN and light/dark two-card layout at mobile/desktop widths\n` +
  `Boundary: production build + declared HTTP fixtures; no editor, live provider, or PostgreSQL\n`);

const playwright = resolve(root, "frontend/node_modules/@playwright/test/cli.js");
const runner = resolve(root, "scripts/verification/production-server.mjs");
const result = spawnSync(process.execPath, [runner, "--port", port, "--command-timeout", "180000", "--report", serverReport, "--", process.execPath, playwright, "test", "--config", "frontend/tests/generation/playwright.config.mts", "frontend/tests/generation/studio-workflow.spec.ts"], {
  cwd: root,
  env: { ...process.env, BROWSER_REPORT_DIR: reportDirectory },
  encoding: "utf8",
  maxBuffer: 16 * 1024 * 1024,
  timeout: 210_000,
});
process.stdout.write(result.stdout || "");
process.stderr.write(result.stderr || "");

let browser;
try { browser = JSON.parse(readFileSync(browserReport, "utf8")); } catch { browser = null; }
const summary = {
  scope: "image-generation",
  fixtureMode: "production build + declared HTTP fixtures",
  excludes: ["editor", "live image provider", "PostgreSQL"],
  status: result.status === 0 && browser?.stats?.unexpected === 0 && browser?.stats?.skipped === 0 ? "pass" : "fail",
  executed: browser?.stats?.expected ?? 0,
  passed: browser ? browser.stats.expected - (browser.stats.unexpected ?? 0) - (browser.stats.skipped ?? 0) : 0,
  failed: browser?.stats?.unexpected ?? 0,
  browserReport,
  serverReport,
};
writeFileSync(resolve(reportDirectory, "summary.json"), JSON.stringify(summary, null, 2) + "\n");
process.stdout.write(JSON.stringify(summary) + "\n");
process.exitCode = summary.status === "pass" ? 0 : 1;
