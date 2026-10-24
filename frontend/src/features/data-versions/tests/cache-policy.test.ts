import { expect, it } from "vitest";
import { VersionCacheStore } from "../cache";
import type { DocumentSpec } from "../../editor/types";

const scope = { userId: "user", projectId: "project", artifactId: "artifact", sessionEpoch: 0 };
const entry = { versions: [{ revision: 1, createdAt: "2026-10-22T00:00:00Z" }], hasMore: false, offset: 1, snapshots: new Map() };
const snapshot: DocumentSpec = { schemaVersion: 1, documentId: "doc", revision: 1, canvas: { width: 800, height: 600, backgroundColor: "#ffffff" }, theme: { fontFamily: "Inter", primaryColor: "#000000" }, elements: [] };

it("R10-T03: list entries expire after 30 seconds rather than living forever", () => {
  let now = 0;
  const cache = new VersionCacheStore({ now: () => now });
  cache.set(scope, entry);
  now = 29000;
  expect(cache.get(scope)?.versions[0].revision).toBe(1);
  now = 31000;
  expect(cache.get(scope)).toBeUndefined();
});

it("R10-T03: keeps only 32 scopes and evicts the least recently read scope", () => {
  const cache = new VersionCacheStore();
  for (let index = 0; index < 32; index++) cache.set({ ...scope, artifactId: String(index) }, entry);
  expect(cache.get({ ...scope, artifactId: "0" })).toBeDefined();
  cache.set({ ...scope, artifactId: "32" }, entry);
  expect(cache.get({ ...scope, artifactId: "1" })).toBeUndefined();
  expect(cache.get({ ...scope, artifactId: "0" })).toBeDefined();
});

it("R10-T03: keeps at most 8 snapshots per scope, independently of list TTL", () => {
  let now = 0;
  const cache = new VersionCacheStore({ now: () => now });
  cache.set(scope, entry);
  for (let revision = 1; revision <= 8; revision++) cache.setSnapshot(scope, revision, { ...snapshot, revision });
  expect(cache.getSnapshot(scope, 1)?.revision).toBe(1);
  cache.setSnapshot(scope, 9, { ...snapshot, revision: 9 });
  expect(cache.getSnapshot(scope, 2)).toBeUndefined();
  now = 31000;
  expect(cache.get(scope)).toBeUndefined();
  expect(cache.getSnapshot(scope, 1)?.revision).toBe(1);
});

it("R10-T05: cached lists and snapshots cannot be mutated through input or returned values", () => {
  const cache = new VersionCacheStore();
  const input = structuredClone(entry);
  const document = structuredClone(snapshot);
  cache.set(scope, input);
  cache.setSnapshot(scope, 1, document);
  input.versions[0].revision = 99;
  document.canvas.width = 1;
  cache.get(scope)!.versions[0].revision = 77;
  cache.getSnapshot(scope, 1)!.canvas.width = 2;
  expect(cache.get(scope)!.versions[0].revision).toBe(1);
  expect(cache.getSnapshot(scope, 1)!.canvas.width).toBe(800);
});

it("R10-T04: ending a session rejects late writes even for the same user logging in again", () => {
  const cache = new VersionCacheStore();
  cache.set(scope, entry);
  cache.endSession();
  cache.set(scope, entry);
  cache.setSnapshot(scope, 1, snapshot);
  expect(cache.get(scope)).toBeUndefined();
  expect(cache.getSnapshot(scope, 1)).toBeUndefined();
  const next = { ...scope, sessionEpoch: cache.sessionEpoch };
  cache.set(next, entry);
  expect(cache.get(next)?.versions[0].revision).toBe(1);
});

it("R10-T05: commit invalidation drops only the mutable list, preserving immutable previews", () => {
  const cache = new VersionCacheStore();
  cache.set(scope, entry);
  cache.setSnapshot(scope, 1, snapshot);
  cache.invalidateList(scope);
  expect(cache.get(scope)).toBeUndefined();
  expect(cache.getSnapshot(scope, 1)?.revision).toBe(1);
});

it("R10-T05: a refreshed list does not erase an already-cached immutable snapshot", () => {
  const cache = new VersionCacheStore();
  cache.setSnapshot(scope, 1, snapshot);
  cache.set(scope, entry);
  expect(cache.getSnapshot(scope, 1)?.canvas.width).toBe(800);
});
