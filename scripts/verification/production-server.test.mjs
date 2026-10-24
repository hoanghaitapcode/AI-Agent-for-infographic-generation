import { test } from "node:test";
import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { createServer } from "node:net";
import { createServer as createHTTPServer } from "node:http";
import { mkdtemp, readFile, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

const cli = fileURLToPath(new URL("./production-server.mjs", import.meta.url));
async function freePort() {
  const server = createServer();
  await new Promise(resolve => server.listen(0, "127.0.0.1", resolve));
  const port = server.address().port;
  await new Promise(resolve => server.close(resolve));
  return port;
}
async function run(port, report, code, args = []) {
  const child = spawn(process.execPath, [cli, "--port", String(port), "--report", report, ...args, "--", process.execPath, "-e", code], { stdio: ["ignore", "pipe", "pipe"] });
  let output = "";
  child.stdout.on("data", chunk => { output += chunk; });
  child.stderr.on("data", chunk => { output += chunk; });
  const status = await new Promise(resolve => child.on("close", resolve));
  return { status, output };
}

test("R14-T07: command sees an HTTP-ready production server, then its owned listener closes", async () => {
  const dir = await mkdtemp(join(tmpdir(), "r14-server-test-"));
  const port = await freePort();
  const reportPath = join(dir, "report.json");
  try {
    const result = await run(port, reportPath, "fetch(process.env.BROWSER_BASE_URL + '/login').then(async r => { if (r.status !== 200 || !(await r.text()).includes('lang=')) process.exit(2); })");
    assert.equal(result.status, 0, result.output);
    const report = JSON.parse(await readFile(reportPath, "utf8"));
    assert.equal(report.server.ready, true);
    assert.equal(report.server.stopped, true);
    assert.equal(report.command.exit_code, 0);
    const probe = createServer();
    await new Promise((resolve, reject) => { probe.once("error", reject); probe.listen(port, "127.0.0.1", resolve); });
    await new Promise(resolve => probe.close(resolve));
  } finally { await rm(dir, { recursive: true, force: true }); }
});

test("R14-T07: command failure is preserved and the production listener is still cleaned", async () => {
  const dir = await mkdtemp(join(tmpdir(), "r14-server-failure-"));
  try {
    const result = await run(await freePort(), join(dir, "report.json"), "process.exit(7)");
    assert.equal(result.status, 1, result.output);
    const report = JSON.parse(await readFile(join(dir, "report.json"), "utf8"));
    assert.equal(report.command.exit_code, 7);
    assert.equal(report.server.ready, true);
    assert.equal(report.server.stopped, true);
  } finally { await rm(dir, { recursive: true, force: true }); }
});

test("R14-T07: timed-out command is killed before its production server is cleaned", async () => {
  const dir = await mkdtemp(join(tmpdir(), "r14-server-timeout-"));
  try {
    const result = await run(await freePort(), join(dir, "report.json"), "console.log('OWNED_CHILD_PID=' + process.pid); setInterval(() => {}, 1000)", ["--command-timeout", "500"]);
    assert.equal(result.status, 1, result.output);
    const report = JSON.parse(await readFile(join(dir, "report.json"), "utf8"));
    assert.equal(report.reason, "production_command_timeout");
    assert.equal(report.server.stopped, true);
    assert.equal(report.command.stopped, true);
    const pid = Number(result.output.match(/OWNED_CHILD_PID=(\d+)/)?.[1]);
    assert.ok(pid > 0);
    assert.throws(() => process.kill(pid, 0), { code: "ESRCH" });
  } finally { await rm(dir, { recursive: true, force: true }); }
});

test("R14-T07: occupied port is not reused and its unrelated server is never killed", async () => {
  const other = createHTTPServer((_, response) => response.end("<html>Unrelated service</html>"));
  await new Promise(resolve => other.listen(0, "127.0.0.1", resolve));
  const port = other.address().port;
  const dir = await mkdtemp(join(tmpdir(), "r14-server-occupied-"));
  try {
    const result = await run(port, join(dir, "report.json"), "console.log('COMMAND_MUST_NOT_RUN')");
    assert.equal(result.status, 1, result.output);
    const report = JSON.parse(await readFile(join(dir, "report.json"), "utf8"));
    assert.equal(report.reason, "production_port_in_use");
    assert.equal(report.command.status, "not_run");
    assert.doesNotMatch(result.output, /COMMAND_MUST_NOT_RUN/);
    assert.equal((await fetch(`http://127.0.0.1:${port}`)).status, 200);
  } finally {
    await new Promise(resolve => other.close(resolve));
    await rm(dir, { recursive: true, force: true });
  }
});
