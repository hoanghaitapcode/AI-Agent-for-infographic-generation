import { afterEach, expect, it, vi } from "vitest";
import { sessionIdentity } from "@/features/auth/session-identity";
import { SessionReadCache } from "./session-read-cache";

afterEach(() => { sessionIdentity.end(); vi.useRealTimers(); });

it("shares in-flight reads, reuses a response, and expires it", async () => {
  vi.useFakeTimers();
  const cache = new SessionReadCache<number>(1000);
  const load = vi.fn(async () => 42);
  await Promise.all([cache.read("a", load), cache.read("a", load)]);
  await cache.read("a", load);
  expect(load).toHaveBeenCalledTimes(1);
  await vi.advanceTimersByTimeAsync(1001);
  await cache.read("a", load);
  expect(load).toHaveBeenCalledTimes(2);
});

it("never caches failed reads and bounds retained scopes", async () => {
  const cache = new SessionReadCache<number>(1000, 1);
  const fail = vi.fn(async () => { throw new Error("offline"); });
  await expect(cache.read("a", fail)).rejects.toThrow("offline");
  const load = vi.fn(async () => 1);
  await cache.read("a", load);
  await cache.read("b", load);
  await cache.read("a", load);
  expect(load).toHaveBeenCalledTimes(3);
});

it("fences a pending response after account/session changes", async () => {
  const cache = new SessionReadCache<number>(1000);
  let finish!: (value: number) => void;
  let signal!: AbortSignal;
  const old = cache.read("a", current => { signal = current; return new Promise(resolve => { finish = resolve; }); });
  const rejected = expect(old).rejects.toThrow();
  sessionIdentity.begin("another-account");
  expect(signal.aborted).toBe(true);
  finish(1);
  await rejected;
  expect(await cache.read("a", async () => 2)).toBe(2);
});
