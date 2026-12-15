import { test } from "node:test";
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync, existsSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

const requiredTestCount = JSON.parse(readFileSync(new URL("./required-db-tests.json", import.meta.url), "utf8")).length;

test("R14-T03: owned disposable DB runs migrations, seed twice and complete required inventory, then is removed", { timeout: 180_000 }, () => {
  const dir = mkdtempSync(join(tmpdir(), "r14-db-acceptance-"));
  try {
    const result = spawnSync(process.execPath, [fileURLToPath(new URL("./database.mjs", import.meta.url)), "--provision", "--required", "--report", join(dir, "database.json")], {
      encoding: "utf8", timeout: 150_000, env: { ...process.env, TEST_DATABASE_URL: "", RUN_BROWSER_TESTS: "" },
    });
    assert.equal(result.error, undefined);
    const report = JSON.parse(readFileSync(join(dir, "database.json"), "utf8"));
    assert.equal(result.status, 0, result.stdout + result.stderr);
    assert.equal(report.status, "pass");
    assert.deepEqual(report.required, { executed: requiredTestCount, pass: requiredTestCount, fail: 0, skip: 0, not_run: 0 });
    for (const name of ["migrate-up", "migrate-down", "migrate-up-again", "seed-first", "seed-again", "go-test", "inventory"]) {
      assert.ok(report.steps.some(step => step.name === name && step.status === "pass"), name);
    }
    assert.equal(report.container.removed, true);
    assert.equal(report.optional[0].status, "skip");
    assert.equal(existsSync(fileURLToPath(new URL("../../backend/internal/integration/storage", import.meta.url))), false, "DB fixture files must remain in disposable test storage");
    const removed = spawnSync("docker", ["inspect", report.container.name], { encoding: "utf8" });
    assert.notEqual(removed.status, 0, "only the newly created test container should have been removed");
  } finally { rmSync(dir, { recursive: true, force: true }); }
});
