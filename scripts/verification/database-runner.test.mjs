import { test } from "node:test";
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

const cli = fileURLToPath(new URL("./database.mjs", import.meta.url));
const requiredTestCount = JSON.parse(readFileSync(new URL("./required-db-tests.json", import.meta.url), "utf8")).length;
function run(env = {}, args = []) {
  const dir = mkdtempSync(join(tmpdir(), "r14-db-runner-"));
  try {
    const result = spawnSync(process.execPath, [cli, "--report", join(dir, "report.json"), ...args], {
      encoding: "utf8", env: { ...process.env, TEST_DATABASE_URL: "", ...env }, timeout: 30_000,
    });
    assert.equal(result.error, undefined);
    return { ...result, report: JSON.parse(readFileSync(join(dir, "report.json"), "utf8")) };
  } finally { rmSync(dir, { recursive: true, force: true }); }
}

test("R14-T05: missing database is explicitly not_run in optional local mode", () => {
  const result = run();
  assert.equal(result.status, 0);
  assert.equal(result.report.status, "not_run");
  assert.deepEqual(result.report.required, { executed: 0, pass: 0, fail: 0, skip: 0, not_run: requiredTestCount });
  assert.equal(result.report.steps.length, 0);
});

test("required CI lane fails when database is missing, with zero false passes", () => {
  const result = run({}, ["--required"]);
  assert.equal(result.status, 1);
  assert.equal(result.report.status, "fail");
  assert.equal(result.report.reason, "TEST_DATABASE_URL_required");
  assert.deepEqual(result.report.required, { executed: 0, pass: 0, fail: 0, skip: 0, not_run: requiredTestCount });
});

test("a configured URL never authorizes destructive migrations without disposable acknowledgement", () => {
  const result = run({ TEST_DATABASE_URL: "postgres://r14_user_sentinel:r14_password_sentinel@127.0.0.1:1/r14_test?sslmode=require", TEST_DATABASE_DISPOSABLE: "" });
  assert.equal(result.status, 1);
  assert.equal(result.report.reason, "TEST_DATABASE_DISPOSABLE_confirmation_required");
  assert.equal(result.report.steps.length, 0);
  assert.doesNotMatch(result.stdout + result.stderr, /r14_user_sentinel|r14_password_sentinel/);
});

test("R14-T04: acknowledged unreachable DB fails a real migration command with redacted logs", () => {
  const result = run({ TEST_DATABASE_URL: "postgres://r14_user_sentinel:r14_password_sentinel@127.0.0.1:1/r14_test?sslmode=require&connect_timeout=1", TEST_DATABASE_DISPOSABLE: "1" });
  assert.equal(result.status, 1);
  assert.equal(result.report.status, "fail");
  const failed = result.report.steps.find(step => step.name === "migrate-up");
  assert.equal(failed.status, "fail");
  assert.equal(failed.error, undefined, "this must reach goose/DB, not fail from a missing executable");
  assert.doesNotMatch(result.stdout + result.stderr, /r14_user_sentinel|r14_password_sentinel/);
});
