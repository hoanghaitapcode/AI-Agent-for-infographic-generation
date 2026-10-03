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

  describe("Restore API", () => {
    it("gọi POST /api/v1/projects/:id/restore với sourceRevision và baseRevision thành công", async () => {
      const restoredSpec: DocumentSpec = {
        ...mockSpec,
        revision: 6,
      };

      const mockFetch = vi.fn().mockResolvedValue({
        ok: true,
        status: 200,
        json: async () => restoredSpec,
      });

      const api = createVersionAPI(mockFetch as unknown as typeof fetch);
      const result = await api.restore("project-abc", 2, 5);

      expect(mockFetch).toHaveBeenCalledWith(
        "/api/v1/projects/project-abc/restore",
        expect.objectContaining({
          method: "POST",
          headers: {
            "Content-Type": "application/json",
          },
          body: JSON.stringify({
            sourceRevision: 2,
            baseRevision: 5,
          }),
        })
      );
      expect(result.revision).toBe(6);
      expect(result.elements[0].id).toBe("elem-1");
    });

    it("từ chối gọi API restore nếu sourceRevision hoặc baseRevision không hợp lệ", async () => {
      const mockFetch = vi.fn();
      const api = createVersionAPI(mockFetch as unknown as typeof fetch);

      await expect(api.restore("project-abc", 0, 5)).rejects.toThrow(
        "Yêu cầu không hợp lệ. Số revision phải là số nguyên dương."
      );
      await expect(api.restore("project-abc", 2, -1)).rejects.toThrow(
        "Yêu cầu không hợp lệ. Số revision phải là số nguyên dương."
      );
      expect(mockFetch).not.toHaveBeenCalled();
    });

    it("ném VersionAPIError với mã revision_conflict và currentRevision khi API trả 409", async () => {
      const mockFetch = vi.fn().mockResolvedValue({
        ok: false,
        status: 409,
        json: async () => ({
          error: {
            code: "revision_conflict",
            message: "conflict: document revision changed from 5 to 6",
            currentRevision: 6,
          },
        }),
      });

      const api = createVersionAPI(mockFetch as unknown as typeof fetch);

      try {
        await api.restore("project-abc", 2, 5);
        expect.unreachable("should have thrown");
      } catch (err: unknown) {
        expect(err).toBeInstanceOf(VersionAPIError);
        const apiErr = err as VersionAPIError;
        expect(apiErr.status).toBe(409);
        expect(apiErr.code).toBe("revision_conflict");
        expect(apiErr.currentRevision).toBe(6);
        expect(apiErr.message).toContain("conflict");
      }
    });

    it("ném VersionAPIError với mã invalid_document khi API trả 422 đụng locks", async () => {
      const mockFetch = vi.fn().mockResolvedValue({
        ok: false,
        status: 422,
        json: async () => ({
          error: {
            code: "invalid_document",
            message:
              "lock violation: element elem-1 locked position cannot be moved",
          },
        }),
      });

      const api = createVersionAPI(mockFetch as unknown as typeof fetch);

      try {
        await api.restore("project-abc", 2, 5);
        expect.unreachable("should have thrown");
      } catch (err: unknown) {
        expect(err).toBeInstanceOf(VersionAPIError);
        const apiErr = err as VersionAPIError;
        expect(apiErr.status).toBe(422);
        expect(apiErr.code).toBe("invalid_document");
        expect(apiErr.message).toContain("lock violation");
      }
    });

    it("ném VersionAPIError khi snapshot nguồn hoặc project không tìm thấy (404)", async () => {
      const mockFetch = vi.fn().mockResolvedValue({
        ok: false,
        status: 404,
        json: async () => ({
          error: {
            code: "not_found",
            message: "Không tìm thấy phiên bản nguồn",
          },
        }),
      });

      const api = createVersionAPI(mockFetch as unknown as typeof fetch);

      await expect(api.restore("project-abc", 99, 5)).rejects.toMatchObject({
        status: 404,
        code: "not_found",
      });
    });
  });
});

