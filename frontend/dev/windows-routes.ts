import { readdirSync, statSync } from "node:fs";
import { createRequire } from "node:module";
import { join } from "node:path";

type Entry = { accuracy?: number; timestamp?: number; safeTime?: number };
type Watcher = {
  aggregateTimeout: number;
  watch(options: { directories?: string[]; startTime?: number }): void;
  getTimeInfoEntries(): Map<string, Entry | null>;
};

// Next 16.3.5 starts rebuilding the route table on each Watchpack batch
// (5 ms). On Windows, a partial scan can finish after the complete scan.
// Supply existing page files until Watchpack itself has seen all of them.
export function protectInitialRoutes(watcher: Watcher, appDir: string) {
  const pages = readdirSync(appDir, { recursive: true, encoding: "utf8" })
    .filter(file => /(^|[\\/])(page|layout|route)\.[jt]sx?$/.test(file))
    .map(file => join(appDir, file));
  const read = watcher.getTimeInfoEntries;
  watcher.getTimeInfoEntries = function () {
    const entries = read.call(this);
    let complete = true;
    for (const file of pages) {
      if (entries.get(file)?.accuracy !== undefined) continue;
      const stat = statSync(file, { throwIfNoEntry: false });
      if (!stat?.isFile()) continue;
      complete = false;
      entries.set(file, { timestamp: stat.mtimeMs, safeTime: stat.mtimeMs + 1, accuracy: 1 });
    }
    if (complete) this.getTimeInfoEntries = read;
    return entries;
  };
}

export function installWindowsRouteGuard(root: string) {
  const load = createRequire(join(root, "package.json"));
  const { prototype } = load("next/dist/compiled/watchpack") as { prototype: Watcher };
  const watch = prototype.watch;
  // Only intercept the project route scanner, never the bundler's watchers.
  prototype.watch = function (...args) {
    const [options] = args;
    if (this.aggregateTimeout === 5 && options?.startTime === 0 &&
        options.directories?.length === 1 && options.directories[0] === root) {
      prototype.watch = watch;
      protectInitialRoutes(this, join(root, "src", "app"));
    }
    return watch.apply(this, args);
  };
}
