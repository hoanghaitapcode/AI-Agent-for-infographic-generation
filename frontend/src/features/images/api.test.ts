import { describe, expect, it, vi } from "vitest";
import { createImageAPI, ImageAPIError } from "./api";

describe("Image API", () => {
  it("uploadAsset sends multipart request and returns AssetResponse", async () => {
    const mockFetch = vi.fn().mockResolvedValue({
      ok: true,
      json: async () => ({
        assetId: "00000000-0000-0000-0000-000000000001",
        projectId: "11111111-1111-1111-1111-111111111111",
        url: "/api/v1/assets/00000000-0000-0000-0000-000000000001",
        mimeType: "image/png",
        sizeBytes: 1024,
        createdAt: "2026-10-02T10:00:00Z",
      }),
    });

    const api = createImageAPI(mockFetch as unknown as typeof fetch);
    const file = new File(["dummy"], "test.png", { type: "image/png" });
    const res = await api.uploadAsset("11111111-1111-1111-1111-111111111111", file, "prompt text");

    expect(res.assetId).toBe("00000000-0000-0000-0000-000000000001");
    expect(mockFetch).toHaveBeenCalledWith("/api/v1/assets/upload", expect.objectContaining({
      method: "POST",
      credentials: "same-origin",
    }));
  });

  it("uploadAsset throws mapped ImageAPIError for corrupt image or limit errors", async () => {
    const mockFetch = vi.fn().mockResolvedValue({
      ok: false,
      status: 422,
      json: async () => ({
        error: {
          code: "invalid_image",
          message: "Corrupt or truncated image data.",
        },
      }),
    });

    const api = createImageAPI(mockFetch as unknown as typeof fetch);
    const file = new File(["dummy"], "bad.png", { type: "image/png" });
    await expect(api.uploadAsset("11111111-1111-1111-1111-111111111111", file))
      .rejects.toThrow("Corrupt or truncated image data.");

    // Fallback to default message when error.message is missing
    const mockFetchFallback = vi.fn().mockResolvedValue({
      ok: false,
      status: 422,
      json: async () => ({
        error: {
          code: "image_dimensions_exceeded",
        },
      }),
    });
    const apiFallback = createImageAPI(mockFetchFallback as unknown as typeof fetch);
    await expect(apiFallback.uploadAsset("11111111-1111-1111-1111-111111111111", file))
      .rejects.toThrow("Kích thước hình ảnh vượt quá giới hạn tối đa cho phép");
  });

  it("generateImage sends request payload and returns JobResponse", async () => {
    const mockFetch = vi.fn().mockResolvedValue({
      ok: true,
      json: async () => ({
        jobId: "22222222-2222-2222-2222-222222222222",
        status: "queued",
        projectId: "11111111-1111-1111-1111-111111111111",
        targetId: "elem-1",
        baseRevision: 1,
      }),
    });

    const api = createImageAPI(mockFetch as unknown as typeof fetch);
    const res = await api.generateImage("11111111-1111-1111-1111-111111111111", {
      targetId: "elem-1",
      baseRevision: 1,
      prompt: "Illustration prompt",
      idempotencyKey: "key-123",
    });

    expect(res.jobId).toBe("22222222-2222-2222-2222-222222222222");
    expect(res.status).toBe("queued");
  });

  it("generateImage throws ImageAPIError on 409 conflict", async () => {
    const mockFetch = vi.fn().mockResolvedValue({
      ok: false,
      status: 409,
      json: async () => ({
        error: {
          code: "idempotency_conflict",
          message: "Idempotency key reused with different payload.",
        },
      }),
    });

    const api = createImageAPI(mockFetch as unknown as typeof fetch);
    await expect(api.generateImage("11111111-1111-1111-1111-111111111111", {
      targetId: "elem-1",
      baseRevision: 1,
      prompt: "Different prompt",
      idempotencyKey: "key-123",
    })).rejects.toThrow(ImageAPIError);
  });

  it("getJobStatus fetches job details", async () => {
    const mockFetch = vi.fn().mockResolvedValue({
      ok: true,
      json: async () => ({
        jobId: "22222222-2222-2222-2222-222222222222",
        status: "succeeded",
        projectId: "11111111-1111-1111-1111-111111111111",
        targetId: "elem-1",
        baseRevision: 1,
        resultAssetId: "00000000-0000-0000-0000-000000000001",
        assetUrl: "/api/v1/assets/00000000-0000-0000-0000-000000000001",
      }),
    });

    const api = createImageAPI(mockFetch as unknown as typeof fetch);
    const res = await api.getJobStatus("22222222-2222-2222-2222-222222222222");

    expect(res.status).toBe("succeeded");
    expect(res.assetUrl).toBe("/api/v1/assets/00000000-0000-0000-0000-000000000001");
  });

  it("getCapabilities fetches capabilities and providerMode", async () => {
    const mockFetch = vi.fn().mockResolvedValue({
      ok: true,
      json: async () => ({
        providerMode: "mock",
        imageGeneration: {
          available: true,
          providerMode: "mock",
        },
      }),
    });

    const api = createImageAPI(mockFetch as unknown as typeof fetch);
    const res = await api.getCapabilities();

    expect(res.providerMode).toBe("mock");
    expect(res.imageGeneration.available).toBe(true);
    expect(mockFetch).toHaveBeenCalledWith("/api/v1/capabilities", expect.objectContaining({
      method: "GET",
      cache: "no-store",
    }));
  });

  it("generateImage throws mapped ImageAPIError on 503 provider_unavailable", async () => {
    const mockFetch = vi.fn().mockResolvedValue({
      ok: false,
      status: 503,
      json: async () => ({
        error: {
          code: "provider_unavailable",
          message: "Image generation provider is currently unavailable.",
        },
      }),
    });

    const api = createImageAPI(mockFetch as unknown as typeof fetch);
    await expect(api.generateImage("11111111-1111-1111-1111-111111111111", {
      targetId: "elem-1",
      baseRevision: 1,
      prompt: "Prompt",
    })).rejects.toThrow("Image generation provider is currently unavailable.");
  });
});
