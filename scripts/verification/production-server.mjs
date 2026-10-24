import { spawn, spawnSync } from "node:child_process";
import { mkdir, writeFile } from "node:fs/promises";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { parseArgs } from "node:util";
import { createServer } from "node:net";
import { setTimeout as delay } from "node:timers/promises";

const root = fileURLToPath(new URL("../../", import.meta.url));
const frontend = resolve(root, "frontend");
const { values, positionals } = parseArgs({ allowPositionals: true, options: {
  port: { type: "string", default: process.env.BROWSER_PORT || "18085" },
  report: { type: "string", default: resolve(frontend, "test-results/production-server.json") },
  timeout: { type: "string", default: "30000" },
  "command-timeout": { type: "string", default: "600000" },
} });
const port = Number(values.port);
const baseURL = `http://127.0.0.1:${port}`;
const revision = spawnSync("git", ["-c", `safe.directory=${root.replaceAll("\\", "/").replace(/\/$/, "")}`, "rev-parse", "HEAD"], { cwd: root, encoding: "utf8" });
const report = {
  lane: "production-server", commit: revision.stdout?.trim() || "unknown", status: "fail",
  server: { port, ready: false, stopped: false },
  command: { program: positionals[0], status: "not_run", exit_code: null },
};
let server;
let command;
const interruption = new AbortController();
const onInterrupt = () => interruption.abort();
process.once("SIGINT", onInterrupt);
process.once("SIGTERM", onInterrupt);
function settled(child) { return child.exitCode !== null || child.signalCode !== null; }
async function stop(child) {
  if (!child || settled(child)) return;
  // Kill only the tree/group we spawned, never processes selected by name/port.
  if (process.platform === "win32") {
    spawnSync("taskkill", ["/PID", String(child.pid), "/T", "/F"], { stdio: "ignore", timeout: 5000 });
  } else {
    try { process.kill(-child.pid, "SIGTERM"); } catch (error) { if (error.code !== "ESRCH") throw error; }
  }
  const deadline = Date.now() + 5000;
  while (!settled(child) && Date.now() < deadline) await delay(50);
  if (!settled(child)) {
    child.kill("SIGKILL");
    const forcedDeadline = Date.now() + 5000;
    while (!settled(child) && Date.now() < forcedDeadline) await delay(50);
    if (!settled(child)) throw new Error("owned_process_cleanup_failed");
  }
}
try {
  if (!Number.isInteger(port) || port < 1 || port > 65535 || !positionals.length) throw new Error("invalid_runner_arguments");
  for (const budget of [values.timeout, values["command-timeout"]]) {
    if (!Number.isSafeInteger(Number(budget)) || Number(budget) <= 0) throw new Error("invalid_runner_timeout");
  }
  const portProbe = createServer();
  await new Promise((resolve, reject) => {
    portProbe.once("error", () => reject(new Error("production_port_in_use")));
    portProbe.listen({ host: "127.0.0.1", port, exclusive: true }, resolve);
  });
  await new Promise(resolve => portProbe.close(resolve));
  server = spawn(process.execPath, ["node_modules/next/dist/bin/next", "start", "--hostname", "127.0.0.1", "--port", String(port)], { cwd: frontend, stdio: "ignore", detached: process.platform !== "win32" });
  report.server.pid = server.pid;
  const deadline = Date.now() + Number(values.timeout);
  while (Date.now() < deadline) {
    if (interruption.signal.aborted) throw new Error("production_runner_interrupted");
    if (settled(server)) throw new Error("production_server_exited_before_ready");
    try {
      const response = await fetch(baseURL + "/login", { signal: AbortSignal.timeout(1000) });
      if (response.ok && (await response.text()).includes("<html")) { report.server.ready = true; break; }
    } catch { /* A live HTTP response, not a fixed sleep, establishes readiness. */ }
    await delay(100);
  }
  if (!report.server.ready) throw new Error("production_server_readiness_timeout");
  command = spawn(positionals[0], positionals.slice(1), {
    cwd: root, stdio: "inherit", detached: process.platform !== "win32", env: {
      ...process.env, BROWSER_BASE_URL: baseURL, AUTH_BASE_URL: baseURL,
      LANDING_BASE_URL: baseURL, GENERATION_BASE_URL: baseURL,
    },
  });
  report.command.status = "running";
  const exitCode = await new Promise((resolve, reject) => {
    const timer = setTimeout(() => reject(new Error("production_command_timeout")), Number(values["command-timeout"]));
    const abort = () => reject(new Error("production_runner_interrupted"));
    const clean = () => { clearTimeout(timer); interruption.signal.removeEventListener("abort", abort); };
    interruption.signal.addEventListener("abort", abort, { once: true });
    command.once("error", error => { clean(); reject(error); });
    command.once("close", code => { clean(); resolve(code); });
    if (interruption.signal.aborted) abort();
  });
  report.command = { ...report.command, status: exitCode === 0 ? "pass" : "fail", exit_code: exitCode };
  report.status = exitCode === 0 ? "pass" : "fail";
} catch (error) { report.reason = error.code || error.message; if (command) report.command.status = "fail"; }
finally {
  try { await stop(command); }
  catch { report.status = "fail"; report.reason = "owned_command_cleanup_failed"; }
  try { await stop(server); }
  catch { report.status = "fail"; report.reason = "owned_server_cleanup_failed"; }
  report.server.stopped = !server || settled(server);
  report.command.stopped = !command || settled(command);
  process.removeListener("SIGINT", onInterrupt);
  process.removeListener("SIGTERM", onInterrupt);
  await mkdir(dirname(resolve(values.report)), { recursive: true });
  await writeFile(values.report, JSON.stringify(report, null, 2) + "\n");
  process.stdout.write(JSON.stringify(report) + "\n");
}
process.exitCode = report.status === "pass" ? 0 : 1;
