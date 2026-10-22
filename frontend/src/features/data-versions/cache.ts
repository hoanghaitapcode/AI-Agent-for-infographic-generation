import type { DocumentSpec } from "../editor/types";
import type { VersionSummary } from "./types";
import { sessionIdentity } from "../auth/session-identity";

export const VERSION_CACHE_POLICY = { listTtlMs: 30000, maxScopes: 32, maxSnapshots: 8 } as const;

export interface VersionCacheScope {
  userId: string;
  projectId: string;
  artifactId: string | null;
  sessionEpoch: number;
}

export interface ProjectVersionCache {
  versions: VersionSummary[];
  hasMore: boolean;
  offset: number;
  snapshots: Map<number, DocumentSpec>;
}

export class VersionCacheStore {
  private cache = new Map<string, ProjectVersionCache>();
  private writtenAt = new Map<string, number>();
  private readonly now: () => number;
  private epoch = 0;
  private listeners = new Set<() => void>();
  private invalidationListeners = new Set<(scope: VersionCacheScope) => void>();

  get sessionEpoch(): number { return this.epoch; }
  getSessionEpoch = () => this.epoch;
  subscribeSession = (listener: () => void) => {
    this.listeners.add(listener);
    return () => { this.listeners.delete(listener); };
  };

  endSession(nextEpoch = this.epoch + 1): void {
    if (nextEpoch <= this.epoch) return;
    this.epoch = nextEpoch;
    this.clear();
    for (const listener of this.listeners) listener();
  }

  invalidateList(scope: VersionCacheScope): void {
    if (!this.isCurrent(scope)) return;
    this.writtenAt.delete(this.makeKey(scope));
    for (const listener of this.invalidationListeners) listener(scope);
  }

  subscribeInvalidation(listener: (scope: VersionCacheScope) => void): () => void {
    this.invalidationListeners.add(listener);
    return () => { this.invalidationListeners.delete(listener); };
  }

  constructor({ now = () => Date.now(), initialEpoch = 0 }: { now?: () => number; initialEpoch?: number } = {}) {
    this.now = now;
    this.epoch = initialEpoch;
  }

  private makeKey(scope: VersionCacheScope): string {
    return JSON.stringify([scope.userId, scope.projectId, scope.artifactId, scope.sessionEpoch]);
  }

  isCurrent(scope: VersionCacheScope): boolean {
    return Boolean(scope.userId && scope.userId !== "default-user" && scope.projectId && scope.sessionEpoch === this.epoch);
  }

  private touch(key: string, entry: ProjectVersionCache): void {
    while (entry.snapshots.size > VERSION_CACHE_POLICY.maxSnapshots) entry.snapshots.delete(entry.snapshots.keys().next().value!);
    this.cache.delete(key);
    this.cache.set(key, entry);
    while (this.cache.size > VERSION_CACHE_POLICY.maxScopes) {
      const oldest = this.cache.keys().next().value!;
      this.cache.delete(oldest);
      this.writtenAt.delete(oldest);
    }
  }

  get(scope: VersionCacheScope): ProjectVersionCache | undefined {
    if (!this.isCurrent(scope)) return undefined;
    const key = this.makeKey(scope);
    const stamp = this.writtenAt.get(key);
    const entry = this.cache.get(key);
    if (!entry) return undefined;
    this.touch(key, entry);
    return stamp !== undefined && this.now() - stamp < VERSION_CACHE_POLICY.listTtlMs ? structuredClone(entry) : undefined;
  }

  set(scope: VersionCacheScope, entry: ProjectVersionCache): void {
    if (!this.isCurrent(scope)) return;
    const key = this.makeKey(scope);
    const snapshots = new Map(this.cache.get(key)?.snapshots);
    for (const [revision, snapshot] of entry.snapshots) snapshots.set(revision, snapshot);
    this.touch(key, structuredClone({ ...entry, snapshots }));
    this.writtenAt.set(key, this.now());
  }

  getSnapshot(scope: VersionCacheScope, revision: number): DocumentSpec | undefined {
    if (!this.isCurrent(scope)) return undefined;
    const key = this.makeKey(scope);
    const entry = this.cache.get(key);
    if (entry) this.touch(key, entry);
    const snapshot = entry?.snapshots.get(revision);
    if (snapshot) { entry!.snapshots.delete(revision); entry!.snapshots.set(revision, snapshot); }
    return snapshot ? structuredClone(snapshot) : undefined;
  }

  setSnapshot(scope: VersionCacheScope, revision: number, spec: DocumentSpec): void {
    if (!this.isCurrent(scope)) return;
    const key = this.makeKey(scope);
    const entry = this.cache.get(key) ?? { versions: [], hasMore: true, offset: 0, snapshots: new Map() };
    entry.snapshots.delete(revision);
    entry.snapshots.set(revision, structuredClone(spec));
    this.touch(key, entry);
  }

  clear(userId?: string, projectId?: string): void {
    for (const key of this.cache.keys()) {
      const [user, project] = JSON.parse(key) as [string, string];
      if ((!userId || user === userId) && (!projectId || project === projectId)) {
        this.cache.delete(key);
        this.writtenAt.delete(key);
      }
    }
  }
}

export const versionCache = new VersionCacheStore({ initialEpoch: sessionIdentity.getSnapshot().epoch });
sessionIdentity.subscribe(() => versionCache.endSession(sessionIdentity.getSnapshot().epoch));
