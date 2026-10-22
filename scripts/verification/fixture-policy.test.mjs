import { test } from "node:test";
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { fileURLToPath } from "node:url";

const frontend = fileURLToPath(new URL("../../frontend/", import.meta.url));

test("production browser fixture gate rejects an undeclared API without logging its query", () => {
  const result = spawnSync(process.execPath, ["node_modules/@playwright/test/cli.js", "test", "--config", "tests/verification/playwright.config.mts"], {
    cwd: frontend, encoding: "utf8", timeout: 45_000,
  });
  assert.equal(result.error, undefined);
  assert.notEqual(result.status, 0, "an unmocked API must make the browser suite fail");
  assert.match(result.stdout, /Unmocked API requests:[\s\S]*GET \/api\/v1\/r14-unmocked/);
  assert.doesNotMatch(result.stdout + result.stderr, /r14-fixture-query-sentinel/);
});
