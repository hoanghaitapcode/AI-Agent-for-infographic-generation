import { readFileSync } from "node:fs";
import { parseArgs } from "node:util";

const { values } = parseArgs({ options: { minimum: { type: "string", default: "1" }, "suite-exit": { type: "string", default: "0" } } });
const counts = { executed: 0, pass: 0, fail: 0, skip: 0, not_run: 0 };
let invalid = false;
let globalErrors = false;
let collected = 0;
function collect(suite) {
  return [...(suite.specs || []).flatMap(spec => spec.tests || []), ...(suite.suites || []).flatMap(collect)];
}
try {
  const data = JSON.parse(readFileSync(0, "utf8"));
  globalErrors = Boolean(data.errors?.length);
  const tests = (data.suites || []).flatMap(collect);
  collected = tests.length;
  for (const test of tests) {
    const last = test.results?.at(-1)?.status;
    if (!last) { counts.not_run++; continue; }
    counts.executed++;
    if (last === "skipped") counts.skip++;
    else if (last === "passed" && test.expectedStatus === "passed" && test.status === "expected") counts.pass++;
    else counts.fail++;
  }
} catch { invalid = true; }
counts.not_run += Math.max(0, Number(values.minimum) - collected);
const report = { counts, invalid_input: invalid, global_errors: globalErrors,
  status: values["suite-exit"] === "0" && !invalid && !globalErrors && !counts.fail && !counts.skip && !counts.not_run && counts.pass >= Number(values.minimum) ? "pass" : "fail" };
process.stdout.write(JSON.stringify(report) + "\n");
process.exitCode = report.status === "pass" ? 0 : 1;
