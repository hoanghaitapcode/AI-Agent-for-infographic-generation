import { spawnSync } from "node:child_process";
import { mkdirSync, writeFileSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("../../", import.meta.url));
const mode = process.argv[2];
if (!["backend", "frontend"].includes(mode)) {
  process.stderr.write("Usage: node fast.mjs backend|frontend\n");
  process.exit(1);
}
const directory = resolve(root, "test-results/verification");
mkdirSync(directory, { recursive: true });
const safeGit = ["-c", `safe.directory=${root.replaceAll("\\", "/").replace(/\/$/, "")}`];
const git = spawnSync("git", [...safeGit, "rev-parse", "HEAD"], { cwd: root, encoding: "utf8" });
const report = { lane: `${mode}-fast`, commit: git.stdout.trim() || "unknown", status: "fail", steps: [] };
const cwd = resolve(root, mode === "backend" ? "backend" : "frontend");
function execute(program, args, env = {}, input) {
  return spawnSync(program, args, { cwd, env: { ...process.env, ...env }, encoding: "utf8", timeout: 180_000, maxBuffer: 64 * 1024 * 1024, input });
}
function step(name, program, args) {
  const result = execute(program, args);
  const status = !result.error && result.status === 0 ? "pass" : "fail";
  report.steps.push({ name, command: [program, ...args].join(" "), status, exit_code: result.status });
  if (status === "fail") throw new Error(`${name}_failed`);
  return result.stdout || "";
}
try {
  if (mode === "frontend") {
    const scripts = JSON.parse(readFileSync(resolve(cwd, "package.json"), "utf8")).scripts;
    for (const [name, expected] of Object.entries({ lint: "eslint", typecheck: "next typegen && tsc --noEmit", test: "vitest run", build: "next build" })) {
      if (scripts[name] !== expected) throw new Error(`frontend_${name}_command_changed_review_runner`);
    }
    step("lint", process.execPath, ["node_modules/eslint/bin/eslint.js"]);
    step("typegen", process.execPath, ["node_modules/next/dist/bin/next", "typegen"]);
    step("typecheck", process.execPath, ["node_modules/typescript/bin/tsc", "--noEmit"]);
    const vitestPath = resolve(directory, "vitest.json");
    step("vitest", process.execPath, ["node_modules/vitest/vitest.mjs", "run", "--reporter=json", "--outputFile", vitestPath]);
    const vitest = JSON.parse(readFileSync(vitestPath, "utf8"));
    report.all = { executed: vitest.numTotalTests, pass: vitest.numPassedTests, fail: vitest.numFailedTests, skip: (vitest.numPendingTests || 0) + (vitest.numTodoTests || 0), not_run: 0 };
    if (!vitest.success || report.all.fail || report.all.skip || !report.all.pass) throw new Error("frontend_test_inventory_failed");
    step("build", process.execPath, ["node_modules/next/dist/bin/next", "build"]);
  } else if (mode === "backend") {
    step("go-vet", "go", ["vet", "./..."]);
    const go = execute("go", ["test", "-count=1", "-json", "./..."], { TEST_DATABASE_URL: "", RUN_BROWSER_TESTS: "" });
    report.steps.push({ name: "go-test", command: "go test -count=1 -json ./...", status: !go.error && go.status === 0 ? "pass" : "fail", exit_code: go.status });
    const inventory = execute(process.execPath, [resolve(root, "scripts/verification/go-inventory.mjs"), "--database", "absent", "--go-exit", String(go.status ?? 1), "--commit", report.commit], {}, go.stdout || "");
    const data = JSON.parse(inventory.stdout);
    report.all = data.all;
    report.database_status = data.status;
    report.database_required = data.required;
    if (inventory.status !== 0 || data.status !== "not_run") throw new Error("fast_Go_inventory_failed");
    const sqlc = process.env.SQLC_BIN || "sqlc";
    if (!step("sqlc-version", sqlc, ["version"]).includes("v1.31.1")) throw new Error("sqlc_version_must_be_1_31_1");
    step("sqlc-generate", sqlc, ["generate"]);
    step("sqlc-drift", "git", [...safeGit, "diff", "--exit-code", "--", "internal/platform/dbgen"]);
    step("sqlc-vet", sqlc, ["vet"]);
  } else throw new Error("invalid_fast_lane");
  report.status = "pass";
} catch (error) { report.reason = error.message; }
writeFileSync(resolve(directory, `${mode}-fast.json`), JSON.stringify(report, null, 2) + "\n");
process.stdout.write(JSON.stringify(report) + "\n");
process.exitCode = report.status === "pass" ? 0 : 1;
