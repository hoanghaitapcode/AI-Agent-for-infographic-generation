import { spawnSync } from "node:child_process";
import { mkdirSync, readFileSync, writeFileSync, rmSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("../../", import.meta.url));
const frontend = resolve(root, "frontend");
const baseURL = process.env.BROWSER_BASE_URL || "http://127.0.0.1:18084";
if (!["127.0.0.1", "localhost", "[::1]"].includes(new URL(baseURL).hostname)) throw new Error("Browser fixtures require a local production server");
const directory = resolve(root, "test-results/verification");
const suiteDirectory = resolve(directory, "browser-suites");
mkdirSync(suiteDirectory, { recursive: true });
const git = spawnSync("git", ["-c", `safe.directory=${root.replaceAll("\\", "/").replace(/\/$/, "")}`, "rev-parse", "HEAD"], { cwd: root, encoding: "utf8" });
const report = { lane: "browser", commit: git.stdout.trim() || "unknown", mode: "HTTP fixtures, not PostgreSQL/provider integration", status: "pass", suites: [] };
const env = { ...process.env, BROWSER_BASE_URL: baseURL, AUTH_BASE_URL: baseURL, LANDING_BASE_URL: baseURL, GENERATION_BASE_URL: baseURL, BROWSER_REPORT_DIR: suiteDirectory };

const suites = [
  ["auth", 18, 180_000],
  ["landing", 14, 180_000],
  ["generation", 27, 420_000],
];
for (const [name, minimum, timeout] of suites) {
  const outputFile = resolve(suiteDirectory, `${name}.json`);
  rmSync(outputFile, { force: true }); // Only this runner's prior generated report.
  const args = [resolve(frontend, "node_modules/@playwright/test/cli.js"), "test", "--config", `tests/${name}/playwright.config.mts`];
  const result = spawnSync(process.execPath, args, { cwd: frontend, env, encoding: "utf8", timeout, maxBuffer: 16 * 1024 * 1024 });
  process.stdout.write(result.stdout || "");
  process.stderr.write(result.stderr || "");
  let counts = { executed: 0, pass: 0, fail: 0, skip: 0, not_run: minimum };
  let inventoryStatus = "fail";
  try {
    const inventory = spawnSync(process.execPath, [resolve(root, "scripts/verification/playwright-inventory.mjs"), "--minimum", String(minimum), "--suite-exit", String(result.status ?? 1)], { input: readFileSync(outputFile, "utf8"), encoding: "utf8" });
    const data = JSON.parse(inventory.stdout);
    counts = data.counts;
    inventoryStatus = data.status;
  } catch { /* A missing/invalid report is an incomplete lane, not zero passes. */ }
  const status = !result.error && inventoryStatus === "pass" ? "pass" : "fail";
  report.suites.push({ name, status, ...counts, command: `playwright test --config tests/${name}/playwright.config.mts`, exit_code: result.status });
  if (status !== "pass") report.status = "fail";
}
// The outer node:test worker marks its environment. Run this probe in a fresh test context.
const fixtureEnv = { ...env };
delete fixtureEnv.NODE_TEST_CONTEXT;
const guard = spawnSync(process.execPath, ["--test", resolve(root, "scripts/verification/fixture-policy.test.mjs")], { cwd: root, env: fixtureEnv, encoding: "utf8", timeout: 60_000 });
process.stdout.write(guard.stdout || ""); process.stderr.write(guard.stderr || "");
report.fixture_policy = { status: !guard.error && guard.status === 0 ? "pass" : "fail", command: "node --test scripts/verification/fixture-policy.test.mjs" };
if (report.fixture_policy.status !== "pass") report.status = "fail";
report.all = report.suites.reduce((counts, suite) => {
  for (const key of ["executed", "pass", "fail", "skip", "not_run"]) counts[key] += suite[key];
  return counts;
}, { executed: 0, pass: 0, fail: 0, skip: 0, not_run: 0 });
const output = resolve(directory, "browser.json");
mkdirSync(dirname(output), { recursive: true });
writeFileSync(output, JSON.stringify(report, null, 2) + "\n");
process.stdout.write(JSON.stringify(report) + "\n");
process.exitCode = report.status === "pass" ? 0 : 1;
