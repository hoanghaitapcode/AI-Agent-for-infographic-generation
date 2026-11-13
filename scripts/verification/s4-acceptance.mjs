// Builds the Sprint 4 acceptance report (S4-08) from recorded test results.
//
// The inventory maps every acceptance criterion and test case of the nine
// tickets to the tests that are its evidence. A status is never written by
// hand as "pass": it is derived here from what actually ran.
//
//   pass     all evidence of a fully covered case ran and passed
//   fail     some evidence failed
//   skip     the evidence was skipped in this run (for example no database)
//   blocked  the case cannot be run yet; the inventory says why
//   not_run  no evidence ran, or the evidence covers only part of the case
import { spawnSync } from "node:child_process";
import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { parseArgs } from "node:util";

const root = fileURLToPath(new URL("../../", import.meta.url));
const results = resolve(root, "test-results/verification");
const { values } = parseArgs({ options: {
  inventory: { type: "string", default: fileURLToPath(new URL("./s4-acceptance.json", import.meta.url)) },
  go: { type: "string", default: resolve(results, "database.json.events.jsonl") },
  vitest: { type: "string", default: resolve(results, "vitest.json") },
  browser: { type: "string", default: resolve(results, "browser-suites/generation.json") },
  rubric: { type: "string", default: resolve(results, "s4-rubric.json") },
  out: { type: "string", default: resolve(root, "docs/implementation/sprint-04/s4-08-acceptance-report.md") },
  json: { type: "string", default: resolve(results, "s4-acceptance.json") },
  date: { type: "string", default: new Date().toISOString().slice(0, 10) },
} });

const STATUSES = ["pass", "fail", "skip", "blocked", "not_run"];
const read = path => existsSync(path) ? readFileSync(path, "utf8") : null;
const inventory = JSON.parse(readFileSync(values.inventory, "utf8"));
const requiredDB = new Set(JSON.parse(readFileSync(new URL("./required-db-tests.json", import.meta.url), "utf8")).map(([pkg, test]) => `${pkg}/${test}`));

// Each lane is a map from a test key to pass | fail | skip, or null when the
// lane did not run at all.
function goLane(text) {
  if (text === null) return null;
  const lane = new Map();
  for (const line of text.split(/\r?\n/).filter(Boolean)) {
    try {
      const event = JSON.parse(line);
      const name = (event.Package ?? event.ImportPath ?? "").replace("infocraft.local/api/internal/", "");
      if (event.Test && ["pass", "fail", "skip"].includes(event.Action)) lane.set(`${name}/${event.Test}`, event.Action);
    } catch { /* A malformed line is not evidence. */ }
  }
  return lane;
}
function vitestLane(text) {
  if (text === null) return null;
  const lane = new Map();
  for (const file of JSON.parse(text).testResults ?? []) {
    const name = file.name.replaceAll("\\", "/").split("/frontend/").pop();
    for (const test of file.assertionResults ?? []) {
      lane.set(`${name}::${test.title}`, test.status === "passed" ? "pass" : test.status === "failed" ? "fail" : "skip");
    }
  }
  return lane;
}
function browserLane(text) {
  if (text === null) return null;
  const lane = new Map();
  const visit = suite => {
    for (const spec of suite.specs ?? []) {
      const statuses = (spec.tests ?? []).map(test => test.status);
      const status = statuses.length && statuses.every(value => value === "skipped") ? "skip" : spec.ok && statuses.every(value => value === "expected") ? "pass" : "fail";
      lane.set(`${(spec.file ?? suite.file ?? "").replaceAll("\\", "/").split("/").pop()}::${spec.title}`, status);
    }
    for (const child of suite.suites ?? []) visit(child);
  };
  for (const suite of JSON.parse(text).suites ?? []) visit(suite);
  return lane;
}
const lanes = { go: goLane(read(values.go)), vitest: vitestLane(read(values.vitest)), browser: browserLane(read(values.browser)) };

const problems = [];
const unresolved = [];
function evidenceKey(item) {
  if (item.lane === "go") return `${item.package}/${item.test}`;
  if (item.lane === "vitest" || item.lane === "browser") return `${item.file}::${item.title}`;
  problems.push(`unknown evidence lane ${JSON.stringify(item.lane)}`);
  return "";
}
function evidenceLabel(item) {
  if (item.lane === "go") return { lane: requiredDB.has(`${item.package}/${item.test.split("/")[0]}`) ? "PostgreSQL" : "module (Go)", name: `${item.package}: ${item.test}` };
  if (item.lane === "vitest") return { lane: "module (Vitest)", name: `${item.file.split("/").pop()}: ${item.title}` };
  return { lane: "trình duyệt, fixture HTTP", name: `${item.file}: ${item.title}` };
}
// The result of one evidence item in this run: pass | fail | skip | not_run.
function evidenceResult(item) {
  const lane = lanes[item.lane];
  if (!lane) return "not_run";
  const key = evidenceKey(item);
  if (!lane.has(key)) {
    unresolved.push(`${item.lane}: ${key}`);
    return "not_run";
  }
  return lane.get(key);
}

const caseStatus = new Map();
const seen = new Set();
const unique = id => { if (seen.has(id)) problems.push(`duplicate id ${id}`); seen.add(id); };
for (const task of inventory.tasks) {
  for (const item of task.cases) {
    unique(item.id);
    if (!item.id.startsWith(task.code + "-T")) problems.push(`${item.id} is filed under ${task.code}`);
    if (!["full", "partial", "none"].includes(item.coverage)) problems.push(`${item.id}: coverage must be full, partial or none`);
    if (item.coverage === "full" && !item.evidence?.length) problems.push(`${item.id}: full coverage needs evidence`);
    if (item.coverage !== "full" && !item.blocked && !item.note) problems.push(`${item.id}: say what is missing`);
    if ("status" in item) problems.push(`${item.id}: a case status is derived, not written`);
    item.results = (item.evidence ?? []).map(evidence => ({ ...evidenceLabel(evidence), result: evidenceResult(evidence) }));
    const outcomes = item.results.map(value => value.result);
    item.status = outcomes.includes("fail") ? "fail"
      : item.blocked ? "blocked"
        : item.coverage !== "full" || outcomes.includes("not_run") ? "not_run"
          : outcomes.includes("skip") ? "skip" : "pass";
    caseStatus.set(item.id, item.status);
  }
}
// A criterion is as good as its weakest case.
const combine = statuses => statuses.includes("fail") ? "fail" : statuses.includes("blocked") ? "blocked"
  : statuses.length && statuses.every(status => status === "pass") ? "pass" : "not_run";
const criteria = [];
for (const task of inventory.tasks) {
  for (const item of task.criteria) {
    unique(item.id);
    for (const id of item.cases) if (!caseStatus.has(id)) problems.push(`${item.id} references unknown case ${id}`);
    if (!item.cases.length && !item.derive && !(["not_run", "blocked"].includes(item.status) && item.note)) {
      problems.push(`${item.id}: a criterion without cases needs "derive" or a not_run/blocked status with a note`);
    }
    if (item.cases.length && "status" in item) problems.push(`${item.id}: a criterion with cases has a derived status`);
    if (item.cases.length) {
      item.status = combine(item.cases.map(id => caseStatus.get(id)));
      if (item.blocked && item.status !== "fail") item.status = "blocked";
    }
    criteria.push({ task, item });
  }
}
for (const { task, item } of criteria) {
  if (item.derive !== "other-tasks") continue;
  item.status = combine(criteria.filter(other => other.task !== task).map(other => other.item.status));
  item.note = "Suy ra từ trạng thái các tiêu chí của tám ticket còn lại.";
}

const count = items => Object.fromEntries(STATUSES.map(status => [status, items.filter(item => item.status === status).length]));
const allCases = inventory.tasks.flatMap(task => task.cases);
const summary = { criteria: count(criteria.map(value => value.item)), cases: count(allCases) };
const laneCounts = Object.fromEntries(Object.entries(lanes).map(([name, lane]) =>
  [name, lane ? { ran: true, ...Object.fromEntries(["pass", "fail", "skip"].map(status => [status, [...lane.values()].filter(value => value === status).length])) } : { ran: false }]));

const git = (...args) => spawnSync("git", ["-c", `safe.directory=${root.replaceAll("\\", "/").replace(/\/$/, "")}`, ...args], { cwd: root, encoding: "utf8" }).stdout?.trim() ?? "";
const outPath = relative(root, resolve(values.out)).replaceAll("\\", "/");
const dirty = git("status", "--porcelain").split("\n").filter(line => line.trim() && !line.endsWith(outPath)).length > 0;
const commit = git("rev-parse", "HEAD") || "unknown";

const cell = text => String(text ?? "").replaceAll("|", "\\|").replaceAll("\n", " ");
const label = { pass: "pass", fail: "**fail**", skip: "skip", blocked: "blocked", not_run: "not_run" };
const lines = [];
const push = (...text) => lines.push(...text);
push("# Báo cáo nghiệm thu Sprint 4 (S4-08)", "",
  "File này do `scripts/verification/s4-acceptance.mjs` sinh ra từ kết quả test đã ghi. Không sửa tay: hãy sửa `scripts/verification/s4-acceptance.json` hoặc chạy lại test rồi sinh lại.", "",
  `- Ngày lập: ${values.date}`,
  `- Commit: \`${commit}\`${dirty ? " cộng các thay đổi chưa commit trong working tree" : ""}`,
  `- Phiên bản: ${Object.entries(inventory.versions).map(([name, value]) => `${name} \`${value}\``).join(", ")}`,
  `- Provider trong các lần chạy: văn bản ${inventory.providers.text}; ảnh ${inventory.providers.image}`,
  `- Nguồn tiêu chí: ${inventory.source}`, "");

push("## Kết luận", "",
  "| | pass | fail | skip | blocked | not_run | Tổng |", "| --- | ---: | ---: | ---: | ---: | ---: | ---: |",
  `| Tiêu chí nghiệm thu (AC) | ${STATUSES.map(status => summary.criteria[status]).join(" | ")} | ${criteria.length} |`,
  `| Ca test (TC) | ${STATUSES.map(status => summary.cases[status]).join(" | ")} | ${allCases.length} |`, "");
push(summary.cases.fail || summary.criteria.fail
  ? "Có bằng chứng thất bại. Xem các dòng **fail** bên dưới."
  : "Không có bằng chứng nào thất bại trong lần chạy này.",
"Sprint 4 chưa thể coi là xong khi còn tiêu chí ở trạng thái blocked hoặc not_run.", "");
push("| Ticket | Jira | AC đạt | TC đạt | TC blocked | TC not_run |", "| --- | --- | ---: | ---: | ---: | ---: |");
for (const task of inventory.tasks) {
  const acs = count(task.criteria), tcs = count(task.cases);
  push(`| ${task.code} · ${cell(task.title)} | ${task.jira} | ${acs.pass}/${task.criteria.length} | ${tcs.pass}/${task.cases.length} | ${tcs.blocked} | ${tcs.not_run + tcs.skip} |`);
}
push("", "## Giới hạn", "", ...inventory.limitations.map(text => `- ${text}`), "");

push("## Các lane đã chạy", "", "| Lane | File kết quả | Đã chạy | pass | fail | skip |", "| --- | --- | --- | ---: | ---: | ---: |");
const laneRows = [["Go (module và PostgreSQL)", "go", values.go], ["Vitest", "vitest", values.vitest], ["Trình duyệt, fixture HTTP (nhóm generation)", "browser", values.browser]];
for (const [title, name, path] of laneRows) {
  const value = laneCounts[name];
  push(`| ${title} | \`${relative(root, resolve(path)).replaceAll("\\", "/")}\` | ${value.ran ? "có" : "không"} | ${value.pass ?? "–"} | ${value.fail ?? "–"} | ${value.skip ?? "–"} |`);
}
push("", "Lane tích hợp trình duyệt với backend thật, lane thủ công và lane live với provider thật chưa chạy.", "",
  "Chạy lại từ thư mục gốc của repo:", "", "```bash",
  "node scripts/verification/database.mjs --provision --required   # Go: module + PostgreSQL dùng một lần",
  "node scripts/verification/fast.mjs frontend                     # lint, typecheck, Vitest, build",
  "node scripts/verification/production-server.mjs node scripts/verification/browser.mjs   # trình duyệt, fixture HTTP",
  "node scripts/verification/s4-acceptance.mjs                     # sinh lại báo cáo này", "```", "");

const rubric = read(values.rubric);
if (rubric) {
  push("## Điểm rubric trên bộ dữ liệu dev", "",
    "Điểm thô của provider mô phỏng, đo trên `contracts/fixtures/s4-dev-corpus/corpus.json`. Đây không phải kết quả nghiệm thu của model thật (S4-03-T09).", "",
    "| Bài | Mode | Model | Ý bắt buộc tìm thấy | Dữ kiện giữ nguyên văn | Dữ kiện không có trong nguồn |", "| --- | --- | --- | ---: | ---: | ---: |");
  for (const score of JSON.parse(rubric)) {
    push(`| ${cell(score.article)} | ${cell(score.mode)} | ${cell(score.model)} | ${score.unitsFound}/${score.requiredUnits} | ${score.factsFound}/${score.requiredFacts} | ${score.ungroundedFacts} |`);
  }
  push("");
}

push("## Chi tiết theo ticket", "");
for (const task of inventory.tasks) {
  push(`### ${task.code} · ${task.title} (${task.jira})`, "", "| Tiêu chí | Trạng thái | Nội dung | Ca test | Ghi chú |", "| --- | --- | --- | --- | --- |");
  for (const item of task.criteria) {
    push(`| ${item.id} | ${label[item.status]} | ${cell(item.text)} | ${item.cases.map(id => id.split("-").pop()).join(", ") || "–"} | ${cell(item.blocked ?? item.note ?? "")} |`);
  }
  push("", "| Ca | Trạng thái | Thiết lập và thao tác | Kết quả bắt buộc | Bằng chứng (lane: test → kết quả) | Lý do / phần còn thiếu |", "| --- | --- | --- | --- | --- | --- |");
  for (const item of task.cases) {
    const evidence = item.results.map(value => `${value.lane}: \`${cell(value.name)}\` → ${value.result}`).join("<br>") || "–";
    push(`| ${item.id} | ${label[item.status]} | ${cell(item.setup)} | ${cell(item.expected)} | ${evidence} | ${cell(item.blocked ?? item.note ?? "")} |`);
  }
  push("");
}

const report = {
  lane: "s4-acceptance", commit, dirty, date: values.date, status: problems.length || unresolved.length ? "invalid" : summary.cases.fail || summary.criteria.fail ? "fail" : "ok",
  summary, lanes: laneCounts, problems, unresolved: [...new Set(unresolved)],
  criteria: criteria.map(({ item }) => ({ id: item.id, status: item.status })),
  cases: allCases.map(item => ({ id: item.id, status: item.status })),
};
for (const path of [values.out, values.json]) mkdirSync(dirname(resolve(path)), { recursive: true });
if (!problems.length) writeFileSync(values.out, lines.join("\n") + "\n");
writeFileSync(values.json, JSON.stringify(report, null, 2) + "\n");
process.stdout.write(JSON.stringify({ status: report.status, summary, problems, unresolved: report.unresolved }) + "\n");
// Evidence named in the inventory but absent from a lane that ran is a broken
// mapping, so it fails the run instead of quietly becoming not_run.
process.exitCode = report.status === "ok" ? 0 : 1;
