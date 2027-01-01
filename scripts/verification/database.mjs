import { spawnSync } from "node:child_process";
import { mkdirSync, writeFileSync, mkdtempSync, rmSync } from "node:fs";
import { dirname, resolve, join } from "node:path";
import { fileURLToPath } from "node:url";
import { parseArgs } from "node:util";
import { tmpdir } from "node:os";
import { randomUUID, randomBytes } from "node:crypto";
import { setTimeout as delay } from "node:timers/promises";
import { psqlConnection } from "./psql-connection.mjs";

const root = fileURLToPath(new URL("../../", import.meta.url));
const { values } = parseArgs({ options: {
  report: { type: "string", default: resolve(root, "test-results/verification/database.json") },
  required: { type: "boolean", default: false },
  provision: { type: "boolean", default: false },
} });
const git = spawnSync("git", ["-c", `safe.directory=${root.replaceAll("\\", "/").replace(/\/$/, "")}`, "rev-parse", "HEAD"], { cwd: root, encoding: "utf8" });
const commit = git.stdout?.trim() || "unknown";
const initial = spawnSync(process.execPath, [fileURLToPath(new URL("./go-inventory.mjs", import.meta.url)), "--database", "absent", "--commit", commit], { input: "", encoding: "utf8" });
const report = { ...JSON.parse(initial.stdout), steps: [] };
const backend = resolve(root, "backend");
let url = process.env.TEST_DATABASE_URL || "";
const secrets = [url];
if (url) { try { const parsed = new URL(url); secrets.push(parsed.username, parsed.password, decodeURIComponent(parsed.username), decodeURIComponent(parsed.password)); } catch { /* Omit malformed input entirely. */ } }
const redact = text => secrets.filter(Boolean).sort((a, b) => b.length - a.length).reduce((result, secret) => result.split(secret).join("<REDACTED>"), String(text)).replace(/postgres(?:ql)?:\/\/[^\s"'<>]+/gi, "<REDACTED>");
function execute(program, args, env = {}, input) {
  return spawnSync(program, args, { cwd: backend, encoding: "utf8", timeout: 120_000, maxBuffer: 64 * 1024 * 1024, env: { ...process.env, ...env }, input });
}
function step(name, program, args, env = {}) {
  const result = execute(program, args, env);
  const status = !result.error && result.status === 0 ? "pass" : "fail";
  report.steps.push({ name, status, exit_code: result.status, ...(status === "fail" ? { log: redact((result.stdout || "") + (result.stderr || "")).slice(-4000), error: result.error?.code } : {}) });
  if (status === "fail") throw new Error(`${name}_failed`);
  return result.stdout.trim();
}
const runID = randomUUID();
let containerID;
let containerName;
let tlsDir;
try {
  if (values.provision && url) throw new Error("unset_TEST_DATABASE_URL_before_provisioning");
  if (url && process.env.TEST_DATABASE_DISPOSABLE !== "1") throw new Error("TEST_DATABASE_DISPOSABLE_confirmation_required");
  if (values.required && !url && !values.provision) throw new Error("TEST_DATABASE_URL_required");
  if (values.provision) {
    const password = randomBytes(24).toString("hex"); secrets.push(password);
    tlsDir = mkdtempSync(join(tmpdir(), "infocraft-r14-tls-"));
    step("tls-certificate", process.env.OPENSSL_BIN || "openssl", ["req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "2", "-config", resolve(root, "scripts/verification/postgres-openssl.cnf"), "-keyout", join(tlsDir, "server.key"), "-out", join(tlsDir, "server.crt")]);
    containerName = `infocraft-r14-${runID}`;
    containerID = step("postgres-create", "docker", ["run", "--detach", "--name", containerName,
      "--label", "infocraft.task=R14", "--label", `infocraft.verification-run=${runID}`,
      "--publish", "127.0.0.1::5432", "--env", "POSTGRES_USER=r14_test", "--env", "POSTGRES_DB=r14_test", "--env", "POSTGRES_PASSWORD", "postgres:15-alpine"], { POSTGRES_PASSWORD: password });
    report.container = { name: containerName, removed: false };
    const deadline = Date.now() + 30_000;
    let ready = false;
    while (Date.now() < deadline) {
      // The image's temporary initialization server only accepts Unix sockets.
      // Wait for the final TCP listener, not that short-lived server.
      if (execute("docker", ["exec", containerName, "pg_isready", "-h", "127.0.0.1", "-U", "r14_test", "-d", "r14_test"]).status === 0) { ready = true; break; }
      await delay(200);
    }
    if (!ready) throw new Error("postgres_readiness_timeout");
    step("tls-copy-key", "docker", ["cp", join(tlsDir, "server.key"), `${containerName}:/var/lib/postgresql/data/server.key`]);
    step("tls-copy-cert", "docker", ["cp", join(tlsDir, "server.crt"), `${containerName}:/var/lib/postgresql/data/server.crt`]);
    step("tls-permissions", "docker", ["exec", "--user", "root", containerName, "sh", "-c", "chown postgres:postgres /var/lib/postgresql/data/server.key /var/lib/postgresql/data/server.crt && chmod 600 /var/lib/postgresql/data/server.key"]);
    const sql = (name, statement) => step(name, "docker", ["exec", containerName, "psql", "-U", "r14_test", "-d", "r14_test", "-v", "ON_ERROR_STOP=1", "-c", statement]);
    sql("tls-enable", "ALTER SYSTEM SET ssl TO 'on'");
    sql("tls-reload", "SELECT pg_reload_conf()");
    sql("migration-roles", "CREATE ROLE anon NOLOGIN; CREATE ROLE authenticated NOLOGIN;");
    const inspect = JSON.parse(step("postgres-inspect", "docker", ["inspect", containerName]))[0];
    const port = inspect.NetworkSettings.Ports["5432/tcp"][0].HostPort;
    url = `postgres://r14_test:${password}@127.0.0.1:${port}/r14_test?sslmode=require&connect_timeout=3`; secrets.push(url, "r14_test");
  }
  if (url) {
    const parsed = new URL(url);
    if (!["postgres:", "postgresql:"].includes(parsed.protocol) || !["require", "verify-ca", "verify-full"].includes(parsed.searchParams.get("sslmode"))) throw new Error("TLS_PostgreSQL_URL_required");
    const seed = psqlConnection(url);
    secrets.push(...Object.values(seed.env));
    const goose = process.env.GOOSE_BIN || "goose";
    const gooseEnv = { GOOSE_DRIVER: "postgres", GOOSE_DBSTRING: url };
    if (!step("goose-version", goose, ["-version"]).includes("v3.27.3")) throw new Error("goose_version_must_be_3.27.3");
    for (const [name, command] of [["migrate-up", "up"], ["migrate-down", "down"], ["migrate-up-again", "up"]]) step(name, goose, ["-dir", "db/migrations", command], gooseEnv);
    if (containerName) step("seed-copy", "docker", ["cp", resolve(backend, "db/seed.sql"), `${containerName}:/tmp/r14-seed.sql`]);
    for (const name of ["seed-first", "seed-again"]) {
      if (containerName) step(name, "docker", ["exec", containerName, "psql", "-U", "r14_test", "-d", "r14_test", "-v", "ON_ERROR_STOP=1", "-f", "/tmp/r14-seed.sql"]);
      else step(name, process.env.PSQL_BIN || "psql", ["--no-psqlrc", ...seed.args, "-v", "ON_ERROR_STOP=1", "-f", "db/seed.sql"], seed.env);
    }
    // Packages share this disposable DB and its job queue. Keep their workers from claiming each other's fixtures.
    const goArgs = ["test", "-p=1", "-count=1", "-json", "./..."];
    const go = execute("go", goArgs, { TEST_DATABASE_URL: url, RUN_BROWSER_TESTS: "" });
    report.steps.push({ name: "go-test", status: go.status === 0 && !go.error ? "pass" : "fail", exit_code: go.status });
    const inventory = execute(process.execPath, [fileURLToPath(new URL("./go-inventory.mjs", import.meta.url)), "--go-exit", String(go.status ?? 1), "--commit", commit], {}, go.stdout || "");
    const steps = report.steps;
    Object.assign(report, JSON.parse(inventory.stdout), { steps, command: `go ${goArgs.join(" ")}` });
    delete report.reason;
    report.steps.push({ name: "inventory", status: inventory.status === 0 ? "pass" : "fail", exit_code: inventory.status });
    // Replayable JSON events without auth headers, output bodies or raw logs.
    const events = (go.stdout || "").split(/\r?\n/).filter(Boolean).flatMap(line => {
      try { const { Time, Action, Package, ImportPath, Test, Elapsed } = JSON.parse(line); return [{ Time, Action, Package, ImportPath, Test, Elapsed }]; } catch { return []; }
    });
    mkdirSync(dirname(resolve(values.report)), { recursive: true });
    writeFileSync(values.report + ".events.jsonl", events.map(value => JSON.stringify(value)).join("\n") + "\n");
  }
} catch (error) { report.status = "fail"; report.reason = /^[A-Za-z0-9_]+$/.test(error.message) ? error.message : "database_verification_failed"; }
finally {
  if (containerName) {
    try {
      const info = JSON.parse(execute("docker", ["inspect", containerName]).stdout)[0];
      if ((containerID && info.Id !== containerID) || info.Config.Labels["infocraft.verification-run"] !== runID || info.Config.Labels["infocraft.task"] !== "R14") throw new Error("container_ownership_changed");
      step("postgres-remove", "docker", ["rm", "--force", "--volumes", info.Id]);
      report.container ??= { name: containerName };
      report.container.removed = true;
    } catch { report.status = "fail"; report.reason = "owned_database_cleanup_failed"; }
  }
  if (tlsDir) rmSync(tlsDir, { recursive: true, force: true }); // Only this mkdtemp directory.
}
mkdirSync(dirname(resolve(values.report)), { recursive: true });
writeFileSync(values.report, JSON.stringify(report, null, 2) + "\n");
process.stdout.write(JSON.stringify(report) + "\n");
process.exitCode = report.status === "fail" ? 1 : 0;
