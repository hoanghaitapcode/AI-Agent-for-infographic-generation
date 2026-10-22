import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { getMe, login, logout } from "../api";
import { versionCache } from "../../data-versions/cache";

const user = { id: "user-a", displayName: "A", email: "a@example.com" };
const entry = { versions: [{ revision: 2, createdAt: "2026-10-22T00:00:00Z" }], hasMore: false, offset: 1, snapshots: new Map() };
beforeEach(() => versionCache.clear());
afterEach(() => vi.unstubAllGlobals());

it("R10-T04: confirmed logout clears cached history through the production auth adapter", async () => {
  vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce(Response.json({ user })).mockResolvedValueOnce(Response.json({ message: "Logged out" })));
  await getMe();
  const scope = { userId: user.id, projectId: "project", artifactId: "artifact", sessionEpoch: versionCache.sessionEpoch };
  versionCache.set(scope, entry);
  await logout();
  expect(versionCache.get(scope)).toBeUndefined();
});

it("R10-T01/T04: a verified account change invalidates the old account's scopes", async () => {
  vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce(Response.json({ user })).mockResolvedValueOnce(Response.json({ user: { ...user, id: "user-b" } })));
  await getMe();
  const scope = { userId: user.id, projectId: "project", artifactId: "artifact", sessionEpoch: versionCache.sessionEpoch };
  versionCache.set(scope, entry);
  await getMe();
  expect(versionCache.get(scope)).toBeUndefined();
});

it("R10-T04: successful login starts a new cache lifetime even for the same account", async () => {
  vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce(Response.json({ user })).mockResolvedValueOnce(Response.json({ user })));
  await getMe();
  const scope = { userId: user.id, projectId: "project", artifactId: "artifact", sessionEpoch: versionCache.sessionEpoch };
  versionCache.set(scope, entry);
  await login({ email: user.email, password: "test-password" });
  expect(versionCache.get(scope)).toBeUndefined();
});

it.each(["identity", "logout"])("R10-T04: a 503 %s response preserves the confirmed session's cached draft context", async operation => {
  vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce(Response.json({ user })).mockResolvedValueOnce(Response.json({ error: { code: "dependency_unavailable", message: "Unavailable" } }, { status: 503 })));
  await getMe();
  const scope = { userId: user.id, projectId: "project", artifactId: "artifact", sessionEpoch: versionCache.sessionEpoch };
  versionCache.set(scope, entry);
  await expect(operation === "identity" ? getMe() : logout()).rejects.toThrow();
  expect(versionCache.get(scope)?.versions[0].revision).toBe(2);
});

it("R10-T04: a late identity lookup cannot revive a session after confirmed logout", async () => {
  let resolve!: (response: Response) => void;
  vi.stubGlobal("fetch", vi.fn().mockImplementationOnce(() => new Promise<Response>(done => { resolve = done; })).mockResolvedValueOnce(Response.json({ message: "Logged out" })));
  const pending = getMe();
  const outcome = expect(pending).rejects.toThrow("Session changed");
  await logout();
  resolve(Response.json({ user }));
  await outcome;
  const scope = { userId: user.id, projectId: "project", artifactId: "artifact", sessionEpoch: versionCache.sessionEpoch - 1 };
  versionCache.set(scope, entry);
  expect(versionCache.get(scope)).toBeUndefined();
});

it("R10-T04: a confirmed expired session clears its cached history", async () => {
  vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce(Response.json({ user })).mockResolvedValueOnce(Response.json({ error: { code: "unauthenticated", message: "Expired" } }, { status: 401 })));
  await getMe();
  const scope = { userId: user.id, projectId: "project", artifactId: "artifact", sessionEpoch: versionCache.sessionEpoch };
  versionCache.set(scope, entry);
  await expect(getMe()).rejects.toThrow();
  expect(versionCache.get(scope)).toBeUndefined();
});

it("R10-T04: a malformed identity response is not accepted as logout or another account", async () => {
  vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce(Response.json({ user })).mockResolvedValueOnce(Response.json({ user: { ...user, id: null } })));
  await getMe();
  const scope = { userId: user.id, projectId: "project", artifactId: "artifact", sessionEpoch: versionCache.sessionEpoch };
  versionCache.set(scope, entry);
  await expect(getMe()).rejects.toThrow();
  expect(versionCache.get(scope)?.versions[0].revision).toBe(2);
});
