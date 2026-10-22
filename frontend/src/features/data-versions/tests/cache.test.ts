import { beforeEach, describe, expect, it } from "vitest";
import { versionCache } from "../cache";
import type { DocumentSpec } from "../../editor/types";

const sampleSpec: DocumentSpec = {
  schemaVersion: 1,
  documentId: "22222222-2222-2222-2222-222222222222",
  revision: 1,
  canvas: { width: 1080, height: 1440, backgroundColor: "#ffffff" },
  theme: { fontFamily: "Inter", primaryColor: "#000000" },
  elements: [],
};

describe("VersionCacheStore (Session & Account isolation)", () => {
  beforeEach(() => {
    versionCache.clear();
  });

  it("cô lập cache theo tài khoản người dùng và dự án", () => {
    versionCache.set({ userId: "user-1", projectId: "project-A", artifactId: null, sessionEpoch: 0 }, {
      versions: [{ revision: 2, createdAt: "2026-10-03T10:00:00Z" }],
      hasMore: false,
      offset: 1,
      snapshots: new Map(),
    });

    // Cùng project-A nhưng user-2 không được thấy cache của user-1
    expect(versionCache.get({ userId: "user-2", projectId: "project-A", artifactId: null, sessionEpoch: 0 })).toBeUndefined();

    // user-1 truy cập đúng project-A thì có dữ liệu
    const cached = versionCache.get({ userId: "user-1", projectId: "project-A", artifactId: null, sessionEpoch: 0 });
    expect(cached).toBeDefined();
    expect(cached?.versions[0].revision).toBe(2);
  });

  it("lưu trữ và lấy snapshot theo tài khoản và dự án", () => {
    versionCache.setSnapshot({ userId: "user-1", projectId: "project-A", artifactId: null, sessionEpoch: 0 }, 1, sampleSpec);

    expect(versionCache.getSnapshot({ userId: "user-1", projectId: "project-A", artifactId: null, sessionEpoch: 0 }, 1)).toEqual(
      sampleSpec
    );
    expect(
      versionCache.getSnapshot({ userId: "user-2", projectId: "project-A", artifactId: null, sessionEpoch: 0 }, 1)
    ).toBeUndefined();
  });

  it("xóa cache toàn bộ khi đăng xuất", () => {
    versionCache.set({ userId: "user-1", projectId: "project-A", artifactId: null, sessionEpoch: 0 }, {
      versions: [{ revision: 1, createdAt: "2026-10-03T10:00:00Z" }],
      hasMore: false,
      offset: 1,
      snapshots: new Map(),
    });
    versionCache.set({ userId: "user-2", projectId: "project-B", artifactId: null, sessionEpoch: 0 }, {
      versions: [{ revision: 1, createdAt: "2026-10-03T10:00:00Z" }],
      hasMore: false,
      offset: 1,
      snapshots: new Map(),
    });

    // Giả lập đăng xuất bằng clear()
    versionCache.clear();

    expect(versionCache.get({ userId: "user-1", projectId: "project-A", artifactId: null, sessionEpoch: 0 })).toBeUndefined();
    expect(versionCache.get({ userId: "user-2", projectId: "project-B", artifactId: null, sessionEpoch: 0 })).toBeUndefined();
  });
});
