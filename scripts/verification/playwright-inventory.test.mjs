import { test } from "node:test";
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { fileURLToPath } from "node:url";

const cli = fileURLToPath(new URL("./playwright-inventory.mjs", import.meta.url));
const passed = { expectedStatus: "passed", status: "expected", results: [{ status: "passed" }] };
function run(tests, errors = []) {
  const result = spawnSync(process.execPath, [cli, "--minimum", "2"], { input: JSON.stringify({ suites: [{ specs: [{ tests }] }], errors }), encoding: "utf8" });
  return { ...result, report: result.stdout ? JSON.parse(result.stdout) : undefined };
}
test("R14-T08: collected browser tests with no results are not_run, not executed failures", () => {
  const result = run([passed, { expectedStatus: "passed", results: [] }]);
  assert.equal(result.status, 1);
  assert.deepEqual(result.report?.counts, { executed: 1, pass: 1, fail: 0, skip: 0, not_run: 1 });
});

test("complete expected passes are green; skipped, flaky or global errors are never green", () => {
  assert.equal(run([passed, passed]).status, 0);
  assert.equal(run([passed, { ...passed, results: [{ status: "skipped" }] }]).report.counts.skip, 1);
  assert.equal(run([passed, { ...passed, status: "flaky" }]).status, 1);
  assert.equal(run([passed, passed], [{ message: "setup failed" }]).status, 1);
});
