import { test } from "node:test";
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { fileURLToPath } from "node:url";

const backend = fileURLToPath(new URL("../../backend/", import.meta.url));

test("R14-T04: configured unreachable DB fails artifacts tests without exposing credentials", () => {
  const result = spawnSync("go", ["test", "-count=1", "-v", "./internal/artifacts", "-run", "^TestArtifactAPIIntegration$"], {
    cwd: backend, encoding: "utf8", timeout: 120_000,
    env: { ...process.env, TEST_DATABASE_URL: "postgres://r14_user_sentinel:r14_password_sentinel@127.0.0.1:1/r14_test?sslmode=require&connect_timeout=1" },
  });
  assert.equal(result.error, undefined);
  assert.equal(result.status, 1, "configured DB failure must not produce a successful skip");
  assert.match(result.stdout, /--- FAIL: TestArtifactAPIIntegration/);
  assert.doesNotMatch(result.stdout, /--- SKIP/);
  assert.doesNotMatch(result.stdout + result.stderr, /r14_user_sentinel|r14_password_sentinel/);
});

test("R14-T04: malformed configured URL fails with redacted diagnostics", () => {
  const result = spawnSync("go", ["test", "-count=1", "-v", "./internal/artifacts", "-run", "^TestArtifactAPIIntegration$"], {
    cwd: backend, encoding: "utf8", timeout: 120_000,
    env: { ...process.env, TEST_DATABASE_URL: "postgres://r14_user_sentinel:r14_password_sentinel@[%malformed" },
  });
  assert.equal(result.error, undefined);
  assert.equal(result.status, 1);
  assert.match(result.stdout, /invalid TEST_DATABASE_URL/);
  assert.doesNotMatch(result.stdout + result.stderr, /r14_user_sentinel|r14_password_sentinel|--- SKIP/);
});

test("R14-T05: missing local database is an explicit skip, not database coverage", () => {
  const result = spawnSync("go", ["test", "-count=1", "-v", "./internal/artifacts", "-run", "^TestArtifactAPIIntegration$"], {
    cwd: backend, encoding: "utf8", timeout: 120_000,
    env: { ...process.env, TEST_DATABASE_URL: "" },
  });
  assert.equal(result.error, undefined);
  assert.equal(result.status, 0);
  assert.match(result.stdout, /set TEST_DATABASE_URL/);
  assert.match(result.stdout, /--- SKIP: TestArtifactAPIIntegration/);
});
