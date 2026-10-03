import { describe, expect, it, vi } from "vitest";
import { createVersionAPI, VersionAPIError } from "../api";
import type { DocumentSpec } from "../../editor/types";

const mockSpec: DocumentSpec = {
  schemaVersion: 1,
  documentId: "11111111-1111-1111-1111-111111111111",
  revision: 2,
  canvas: { width: 1080, height: 1440, backgroundColor: "#ffffff" },
  theme: { fontFamily: "Inter", primaryColor: "#059669" },
  elements: [
    {
      id: "elem-1",
      kind: "text",
      role: "heading",
      text: "Infographic Tiêu đề",
      frame: { x: 50, y: 50, width: 400, height: 60 },
      locks: { position: false, size: false, content: false },
      style: {
        fontSize: 32,
        fontWeight: "700",
        color: "#1e293b",
        textAlign: "left",
      },
    },
  ],
};

describe("Version API Client", () => {
  it("gọi GET /api/v1/projects/:id/versions đúng query param phân trang", async () => {
    const mockFetch = vi.fn().mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => ({
        items: [
          { revision: 3, createdAt: "2026-10-03T10:00:00Z" },
          { revision: 2, createdAt: "2026-10-03T09:00:00Z" },
          { revision: 1, createdAt: "2026-10-03T08:00:00Z" },
        ],
        limit: 20,
        offset: 0,
      }),
    });

    const api = createVersionAPI(mockFetch as unknown as typeof fetch);
    const result = await api.list("project-abc", { limit: 20, offset: 0 });

    expect(mockFetch).toHaveBeenCalledWith(
      "/api/v1/projects/project-abc/versions?limit=20&offset=0",
      expect.objectContaining({
        method: "GET",
        credentials: "same-origin",
        cache: "no-store",
      })
    );
    expect(result.items).toHaveLength(3);
    expect(result.items[0].revision).toBe(3);
    expect(result.items[1].revision).toBe(2);
    expect(result.items[2].revision).toBe(1);
  });

  it("gọi GET /api/v1/projects/:id/versions/:revision trả DocumentSpec hợp lệ", async () => {
    const mockFetch = vi.fn().mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => mockSpec,
    });

    const api = createVersionAPI(mockFetch as unknown as typeof fetch);
    const result = await api.get("project-abc", 2);

    expect(mockFetch).toHaveBeenCalledWith(
      "/api/v1/projects/project-abc/versions/2",
      expect.objectContaining({
        method: "GET",
        credentials: "same-origin",
        cache: "no-store",
      })
    );
    expect(result.revision).toBe(2);
    expect(result.canvas.width).toBe(1080);
    expect(result.elements[0].kind).toBe("text");
  });

  it("ném VersionAPIError với mã unauthenticated khi API trả 401", async () => {
    const mockFetch = vi.fn().mockResolvedValue({
      ok: false,
      status: 401,
      json: async () => ({
        error: { code: "unauthenticated", message: "Chưa xác thực" },
      }),
    });

    const api = createVersionAPI(mockFetch as unknown as typeof fetch);

    await expect(api.list("project-abc")).rejects.toThrow(VersionAPIError);
    await expect(api.list("project-abc")).rejects.toMatchObject({
      status: 401,
      code: "unauthenticated",
    });
  });

  it("ném VersionAPIError khi API trả 404 không tìm thấy dự án", async () => {
    const mockFetch = vi.fn().mockResolvedValue({
      ok: false,
      status: 404,
      json: async () => ({
        error: { code: "not_found", message: "Không tìm thấy dự án" },
      }),
    });

    const api = createVersionAPI(mockFetch as unknown as typeof fetch);

    await expect(api.get("project-abc", 99)).rejects.toThrow(VersionAPIError);
    await expect(api.get("project-abc", 99)).rejects.toMatchObject({
      status: 404,
      code: "not_found",
    });
  });

  it("từ chối phản hồi snapshot có cấu trúc spec không hợp lệ", async () => {
    const mockFetch = vi.fn().mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => ({ invalid: "data" }),
    });

    const api = createVersionAPI(mockFetch as unknown as typeof fetch);

    await expect(api.get("project-abc", 1)).rejects.toThrow(
      "Nội dung bản sao (snapshot) trả về không đúng định dạng tài liệu."
    );
  });
});
