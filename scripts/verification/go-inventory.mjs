import { readFileSync } from "node:fs";
import { parseArgs } from "node:util";

const { values } = parseArgs({ options: {
  database: { type: "string", default: "required" },
  commit: { type: "string", default: "unknown" },
  "go-exit": { type: "string", default: "0" },
} });

const required = JSON.parse(readFileSync(new URL("./required-db-tests.json", import.meta.url), "utf8"));
const terminal = new Map();
const started = new Set();
let invalid = false;
const failures = new Set();
for (const line of readFileSync(0, "utf8").split(/\r?\n/).filter(line => line.trim())) {
  try {
    const event = JSON.parse(line);
    if (!event || typeof event !== "object" || typeof event.Action !== "string" || typeof (event.Package ?? event.ImportPath) !== "string" || (event.Test !== undefined && typeof event.Test !== "string")) {
      invalid = true;
      continue;
    }
    event.Package ??= event.ImportPath;
    if (event.Action === "build-fail") failures.add(event.Package);
    if (event.Action === "fail") failures.add(event.Test ? `${event.Package}/${event.Test}` : event.Package);
    const key = `${event.Package}/${event.Test}`;
    if (event.Action === "run") started.add(key);
    if (event.Test && ["pass", "fail", "skip"].includes(event.Action)) terminal.set(key, event.Action);
  } catch { invalid = true; }
}
const tests = required.map(([suffix, test]) => {
  const packageName = `infocraft.local/api/internal/${suffix}`;
  const key = `${packageName}/${test}`;
  return { package: packageName, test, status: started.has(key) ? terminal.get(key) ?? "not_run" : "not_run" };
});
const counts = { executed: tests.filter(value => value.status !== "not_run").length, pass: 0, fail: 0, skip: 0, not_run: 0 };
for (const value of tests) counts[value.status]++;
const optional = "infocraft.local/api/internal/integration/TestEditorBrowserIntegration";
const expectedMissingDBSkip = key => values.database === "absent" && tests.some(value => key === `${value.package}/${value.test}` || key.startsWith(`${value.package}/${value.test}/`));
const unexpectedSkips = [...terminal].filter(([key, action]) => action === "skip" && key !== optional && !key.startsWith(optional + "/") && !expectedMissingDBSkip(key)).map(([test]) => test);
const all = { executed: started.size, pass: 0, fail: 0, skip: 0, not_run: [...started].filter(key => !terminal.has(key)).length };
for (const action of terminal.values()) all[action]++;
const report = {
  lane: "database", status: values.database === "required" && values["go-exit"] === "0" && !invalid && !failures.size && !all.not_run && !unexpectedSkips.length && counts.pass === tests.length ? "pass" : "fail",
  required: counts, all, tests,
  optional: [{ test: "TestEditorBrowserIntegration", status: terminal.get(optional) ?? "not_run" }],
  unexpected_skips: unexpectedSkips, failures: [...failures],
  commit: values.commit, command: "go test -count=1 -json ./...",
  invalid_input: invalid,
};
if (values.database === "absent" && !counts.pass && !counts.fail && !all.not_run && !unexpectedSkips.length && !failures.size && !invalid && values["go-exit"] === "0") {
  report.status = "not_run";
  report.reason = "TEST_DATABASE_URL_absent";
}
process.stdout.write(JSON.stringify(report, null, 2) + "\n");
process.exitCode = report.status === "fail" ? 1 : 0;
