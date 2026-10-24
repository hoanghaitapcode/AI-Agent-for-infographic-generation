import { readFileSync, appendFileSync } from "node:fs";
import { resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("../../", import.meta.url));
const lane = process.argv[2];
if (!["backend-fast", "frontend-fast", "database", "browser"].includes(lane)) throw new Error("Unknown verification lane");
let report;
try { report = JSON.parse(readFileSync(resolve(root, `test-results/verification/${lane}.json`), "utf8")); }
catch { report = { status: "not_run", commit: process.env.GITHUB_SHA || "unknown", reason: "Report missing; lane did not finish" }; }
const counts = report.all || {};
let markdown = `## ${lane}\n\nStatus: **${report.status}**. Commit: \`${report.commit}\`.\n\n`;
markdown += "| Scope | Pass | Fail | Skip | Not run |\n|---|---:|---:|---:|---:|\n";
markdown += `| Tests/subtests | ${counts.pass ?? "—"} | ${counts.fail ?? "—"} | ${counts.skip ?? "—"} | ${counts.not_run ?? "—"} |\n`;
const db = report.required || report.database_required;
if (db) markdown += `| Required DB cases | ${db.pass} | ${db.fail} | ${db.skip} | ${db.not_run} |\n`;
if (report.reason) markdown += `\nReason: ${report.reason}.\n`;
if (report.database_status) markdown += `\nDatabase coverage: ${report.database_status}.\n`;
if (lane === "browser") markdown += "\nHTTP fixtures do not prove PostgreSQL or real-provider integration.\n";
if (process.env.GITHUB_STEP_SUMMARY) appendFileSync(process.env.GITHUB_STEP_SUMMARY, markdown);
process.stdout.write(markdown);
