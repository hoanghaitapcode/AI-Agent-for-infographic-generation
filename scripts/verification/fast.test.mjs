import { test } from "node:test";
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("../../", import.meta.url));
const requiredTestCount = JSON.parse(readFileSync(new URL("./required-db-tests.json", import.meta.url), "utf8")).length;
test("R14 fast lane executes Go tests/vet and pinned sqlc generate/vet/drift with an honest skip report", { timeout: 180_000 }, () => {
  const result = spawnSync(process.execPath, [resolve(root, "scripts/verification/fast.mjs"), "backend"], { cwd: root, encoding: "utf8", timeout: 150_000 });
  assert.equal(result.error, undefined);
  assert.equal(result.status, 0, result.stdout + result.stderr);
  const report = JSON.parse(readFileSync(resolve(root, "test-results/verification/backend-fast.json"), "utf8"));
  assert.equal(report.status, "pass");
  assert.equal(report.database_status, "not_run");
  assert.equal(report.all.fail, 0);
  assert.deepEqual(report.database_required, { executed: requiredTestCount, pass: 0, fail: 0, skip: requiredTestCount, not_run: 0 });
  for (const name of ["go-vet", "go-test", "sqlc-generate", "sqlc-drift", "sqlc-vet"]) assert.ok(report.steps.some(step => step.name === name && step.status === "pass"), name);
});

test("R14 fast lane executes frontend lint/typegen/typecheck/Vitest/build and reports actual test counts", { timeout: 180_000 }, () => {
  const result = spawnSync(process.execPath, [resolve(root, "scripts/verification/fast.mjs"), "frontend"], { cwd: root, encoding: "utf8", timeout: 150_000 });
  assert.equal(result.error, undefined);
  assert.equal(result.status, 0, result.stdout + result.stderr);
  const report = JSON.parse(readFileSync(resolve(root, "test-results/verification/frontend-fast.json"), "utf8"));
  assert.equal(report.status, "pass");
  assert.ok(report.all.pass >= 174);
  assert.equal(report.all.fail, 0);
  assert.equal(report.all.skip, 0);
  for (const name of ["lint", "typegen", "typecheck", "vitest", "build"]) assert.ok(report.steps.some(step => step.name === name && step.status === "pass"), name);
});
