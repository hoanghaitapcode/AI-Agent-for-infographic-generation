import type { DocumentSpec } from "../editor/types";
import type { VersionSummary } from "./types";

export interface ProjectVersionCache {
  versions: VersionSummary[];
  hasMore: boolean;
  offset: number;
  snapshots: Map<number, DocumentSpec>;
}

class VersionCacheStore {
  private cache = new Map<string, ProjectVersionCache>();

  private makeKey(userId: string, projectId: string): string {
    return `${userId}:${projectId}`;
  }

  get(userId: string, projectId: string): ProjectVersionCache | undefined {
    if (!userId || !projectId) return undefined;
    return this.cache.get(this.makeKey(userId, projectId));
  }

  set(userId: string, projectId: string, entry: ProjectVersionCache): void {
    if (!userId || !projectId) return;
    this.cache.set(this.makeKey(userId, projectId), entry);
  }

  getSnapshot(
    userId: string,
    projectId: string,
    revision: number
  ): DocumentSpec | undefined {
    const entry = this.get(userId, projectId);
    return entry?.snapshots.get(revision);
  }

  setSnapshot(
    userId: string,
    projectId: string,
    revision: number,
    spec: DocumentSpec
  ): void {
    if (!userId || !projectId) return;
    let entry = this.get(userId, projectId);
    if (!entry) {
      entry = {
        versions: [],
        hasMore: true,
        offset: 0,
        snapshots: new Map(),
      };
      this.set(userId, projectId, entry);
    }
    entry.snapshots.set(revision, spec);
  }

  /**
   * Xóa cache theo dự án, theo tài khoản người dùng, hoặc toàn bộ khi đăng xuất.
   * Đảm bảo cache của tài khoản cũ không bị lộ sang phiên/tài khoản khác.
   */
  clear(userId?: string, projectId?: string): void {
    if (userId && projectId) {
      this.cache.delete(this.makeKey(userId, projectId));
    } else if (userId) {
      const prefix = `${userId}:`;
      for (const key of this.cache.keys()) {
        if (key.startsWith(prefix)) {
          this.cache.delete(key);
        }
      }
    } else {
      this.cache.clear();
    }
  }
}

export const versionCache = new VersionCacheStore();
