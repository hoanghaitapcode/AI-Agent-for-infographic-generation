import { test } from "node:test";
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

const cli = fileURLToPath(new URL("./s4-acceptance.mjs", import.meta.url));
const go = (name, action) => JSON.stringify({ Package: "infocraft.local/api/internal/planning", Test: name, Action: action });
const evidence = name => ({ lane: "go", package: "planning", test: name });

// Runs the report builder on a small inventory and lane files in a temp folder.
function build({ cases, criteria, events, inventory }) {
  const directory = mkdtempSync(join(tmpdir(), "s4-acceptance-"));
  try {
    const path = name => join(directory, name);
    const args = ["--out", path("report.md"), "--json", path("report.json"), "--vitest", path("none.json"), "--browser", path("none.json"), "--rubric", path("none.json"), "--go", path("go.jsonl"), "--date", "2026-01-01"];
    if (events) writeFileSync(path("go.jsonl"), events.join("\n") + "\n");
    if (!inventory) {
      writeFileSync(path("inventory.json"), JSON.stringify({
        versions: {}, providers: { text: "mock", image: "mock" }, source: "test", limitations: [],
        tasks: [{ code: "S4-99", jira: "SCRUM-0", title: "Sample", cases, criteria }],
      }));
      args.push("--inventory", path("inventory.json"));
    }
    const result = spawnSync(process.execPath, [cli, ...args], { encoding: "utf8" });
    const report = JSON.parse(readFileSync(path("report.json"), "utf8"));
    const status = Object.fromEntries([...report.cases, ...report.criteria].map(item => [item.id, item.status]));
    return { exit: result.status, report, status };
  } finally {
    rmSync(directory, { recursive: true, force: true }); // Only this mkdtemp directory.
  }
}
const full = (id, ...names) => ({ id, setup: "s", expected: "e", coverage: "full", evidence: names.map(evidence) });

test("a case passes only when every piece of its evidence ran and passed", () => {
  const { exit, status } = build({
    events: [go("TestA", "pass"), go("TestB", "pass"), go("TestC", "fail"), go("TestD", "skip")],
    cases: [
      full("S4-99-T01", "TestA", "TestB"),
      full("S4-99-T02", "TestA", "TestC"),
      full("S4-99-T03", "TestA", "TestD"),
      { ...full("S4-99-T04", "TestA"), coverage: "partial", note: "UI is not covered" },
      { id: "S4-99-T05", setup: "s", expected: "e", coverage: "none", evidence: [evidence("TestA")], blocked: "not built" },
      { id: "S4-99-T06", setup: "s", expected: "e", coverage: "none", evidence: [evidence("TestC")], blocked: "not built" },
    ],
    criteria: [
      { id: "S4-99-AC01", text: "t", cases: ["S4-99-T01"] },
      { id: "S4-99-AC02", text: "t", cases: ["S4-99-T01", "S4-99-T04"] },
      { id: "S4-99-AC03", text: "t", cases: ["S4-99-T01", "S4-99-T05"] },
      { id: "S4-99-AC04", text: "t", cases: ["S4-99-T01", "S4-99-T02", "S4-99-T05"] },
      { id: "S4-99-AC05", text: "t", cases: ["S4-99-T01"], blocked: "live smoke has not run" },
    ],
  });
  assert.deepEqual(status, {
    "S4-99-T01": "pass", "S4-99-T02": "fail", "S4-99-T03": "skip", "S4-99-T04": "not_run", "S4-99-T05": "blocked",
    // Failed evidence is never hidden behind a blocked label.
    "S4-99-T06": "fail",
    "S4-99-AC01": "pass", "S4-99-AC02": "not_run", "S4-99-AC03": "blocked", "S4-99-AC04": "fail", "S4-99-AC05": "blocked",
  });
  assert.equal(exit, 1, "failed evidence must fail the run");
});

test("a lane that did not run leaves its cases not_run without failing the report", () => {
  const { exit, status, report } = build({ cases: [full("S4-99-T01", "TestA")], criteria: [{ id: "S4-99-AC01", text: "t", cases: ["S4-99-T01"] }] });
  assert.deepEqual(status, { "S4-99-T01": "not_run", "S4-99-AC01": "not_run" });
  assert.equal(report.lanes.go.ran, false);
  assert.equal(exit, 0);
});

test("evidence missing from a lane that ran is a broken mapping", () => {
  const { exit, report, status } = build({ events: [go("TestA", "pass")], cases: [full("S4-99-T01", "TestRenamed")], criteria: [{ id: "S4-99-AC01", text: "t", cases: ["S4-99-T01"] }] });
  assert.equal(status["S4-99-T01"], "not_run");
  assert.deepEqual(report.unresolved, ["go: planning/TestRenamed"]);
  assert.equal(exit, 1);
});

test("statuses cannot be written by hand and gaps must be explained", () => {
  const { exit, report } = build({
    events: [go("TestA", "pass")],
    cases: [
      { ...full("S4-99-T01", "TestA"), status: "pass" },
      { id: "S4-99-T02", setup: "s", expected: "e", coverage: "full", evidence: [] },
      { id: "S4-99-T03", setup: "s", expected: "e", coverage: "partial", evidence: [evidence("TestA")] },
    ],
    criteria: [
      { id: "S4-99-AC01", text: "t", cases: ["S4-99-T09"] },
      { id: "S4-99-AC02", text: "t", cases: [], status: "pass", note: "trust me" },
    ],
  });
  assert.equal(exit, 1);
  assert.equal(report.status, "invalid");
  for (const pattern of [/T01: a case status is derived/, /T02: full coverage needs evidence/, /T03: say what is missing/, /AC01 references unknown case/, /AC02: a criterion without cases/]) {
    assert.ok(report.problems.some(problem => pattern.test(problem)), `missing problem ${pattern}`);
  }
});

test("the Sprint 4 inventory lists all 45 criteria and 84 cases and passes nothing without results", () => {
  const { exit, report } = build({ inventory: true });
  assert.equal(exit, 0);
  assert.deepEqual(report.problems, []);
  assert.equal(report.criteria.length, 45);
  assert.equal(report.cases.length, 84);
  assert.equal(report.summary.cases.pass + report.summary.criteria.pass, 0);
  assert.equal(new Set(report.cases.map(item => item.id.split("-T")[0])).size, 9);
});
