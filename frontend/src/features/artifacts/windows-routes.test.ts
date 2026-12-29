// @vitest-environment node
import { join } from "node:path";
import { readdirSync } from "node:fs";
import { expect, it } from "vitest";
import { protectInitialRoutes } from "../../../dev/windows-routes";

it("keeps deep project routes in early scans and releases the watcher for HMR", () => {
  const root = join(process.cwd(), "src", "app");
  const artifact = join(root, "projects", "[id]", "(workspace)", "artifacts", "[artifactId]", "page.tsx");
  const generate = join(root, "projects", "[id]", "generate", "page.tsx");
  const files = readdirSync(root, { recursive: true, encoding: "utf8" })
    .filter(file => file.endsWith(".tsx")).map(file => join(root, file));
  const scanned = new Set(files.filter(file => file !== artifact && file !== generate));
  const read = () => new Map([...scanned].map(file => [file, { accuracy: 1 }]));
  const watcher = { aggregateTimeout: 5, watch() {}, getTimeInfoEntries: read };
  protectInitialRoutes(watcher, root);
  for (const late of [generate, artifact]) {
    const snapshot = watcher.getTimeInfoEntries();
    expect(snapshot.has(artifact)).toBe(true);
    expect(snapshot.has(generate)).toBe(true);
    scanned.add(late);
  }
  watcher.getTimeInfoEntries();
  expect(watcher.getTimeInfoEntries).toBe(read);
  scanned.delete(artifact);
  expect(watcher.getTimeInfoEntries().has(artifact)).toBe(false);
});
