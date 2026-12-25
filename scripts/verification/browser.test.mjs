import { test } from "node:test";
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("../../", import.meta.url));
// Allow the three suite budgets and strict-fixture probe, with time for server startup and cleanup.
test("R14-T01/T02/T07: all production suites and strict-fixture policy pass through the owned server runner", { timeout: 940_000 }, () => {
  const result = spawnSync(process.execPath, [resolve(root, "scripts/verification/production-server.mjs"), "--command-timeout", "870000", "--report", resolve(root, "test-results/verification/production-server.json"), "--", process.execPath, resolve(root, "scripts/verification/browser.mjs")], {
    cwd: root, encoding: "utf8", timeout: 910_000, maxBuffer: 16 * 1024 * 1024,
  });
  assert.equal(result.error, undefined);
  assert.equal(result.status, 0, result.stdout + result.stderr);
  const report = JSON.parse(readFileSync(resolve(root, "test-results/verification/browser.json"), "utf8"));
  assert.equal(report.status, "pass");
  assert.equal(report.all.fail, 0);
  assert.equal(report.all.skip, 0);
  assert.ok(report.all.pass >= 59);
  assert.equal(report.fixture_policy.status, "pass");
  assert.deepEqual(report.suites.map(value => value.name), ["auth", "landing", "generation"]);
  const server = JSON.parse(readFileSync(resolve(root, "test-results/verification/production-server.json"), "utf8"));
  assert.equal(server.server.ready, true);
  assert.equal(server.server.stopped, true);
});
