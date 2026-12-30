import { screen, fireEvent, waitFor, cleanup } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { renderWithI18n as render } from "@/i18n/testing";
import { sessionIdentity } from "@/features/auth/session-identity";
import { createArtifactFetch } from "@/lib/api/artifact-fetch";
import { createImageAPI } from "../api";
import { ImageGenerationPanel } from "./ImageGenerationPanel";
import { DocumentPersistence } from "../../editor/persistence";
import type { ImageElement, DocumentSpec } from "../../editor/types";
import type { DocumentAPI } from "../../editor/api/documents";

afterEach(cleanup);

const sampleDoc: DocumentSpec = {
  schemaVersion: 1,
  documentId: "00000000-0000-0000-0000-000000000001",
  revision: 1,
  canvas: { width: 800, height: 600, backgroundColor: "#ffffff" },
  theme: { fontFamily: "Inter", primaryColor: "#000000" },
  elements: [
    {
      id: "elem-img-1",
      kind: "image",
      assetId: null,
      fit: "cover",
      altText: "Header Image",
      frame: { x: 10, y: 60, width: 400, height: 300 },
      locks: { position: false, size: false, content: false },
    },
  ],
};

function createMockDocumentAPI(doc = sampleDoc): DocumentAPI {
  let current = structuredClone(doc);
  return {
    load: vi.fn().mockImplementation(async () => current),
    save: vi.fn().mockImplementation(async (_pid, spec) => {
      current = { ...spec, revision: spec.revision + 1 };
      return current;
    }),
  };
}

describe("ImageGenerationPanel component", () => {
  it("renders placeholder when targetElement is null", () => {
    const api = createMockDocumentAPI();
    const persistence = new DocumentPersistence("proj-1", api);
    render(
      <ImageGenerationPanel
        userId="user-a" artifactId={null} sessionEpoch={0}
        projectId="proj-1"
        targetElement={null}
        baseRevision={1}
        persistence={persistence}
      />
    );

    expect(screen.getByText(/Chọn một phần tử hình ảnh/i)).toBeTruthy();
  });

  it("does not invent a provider mode when the server has not supplied one", async () => {
    const api = createMockDocumentAPI();
    const persistence = new DocumentPersistence("proj-1", api);
    await persistence.load();

    const targetEl = sampleDoc.elements[0] as ImageElement;

    render(
      <ImageGenerationPanel
        userId="user-a" artifactId={null} sessionEpoch={0}
        projectId="proj-1"
        targetElement={targetEl}
        baseRevision={1}
        persistence={persistence}
      />
    );

    expect(screen.getByText(/Provider: chưa được server xác nhận/i)).toBeTruthy();
    expect(screen.getByText("elem-img-1")).toBeTruthy();
    expect(screen.getByText(/r1/)).toBeTruthy();
  });

  it("submits prompt, polls job status, and applies result to element", async () => {
    const docApi = createMockDocumentAPI();
    const persistence = new DocumentPersistence("proj-1", docApi);
    await persistence.load();

    const targetEl = sampleDoc.elements[0] as ImageElement;

    const mockGenerateImage = vi.fn().mockResolvedValue({
      jobId: "22222222-2222-4222-8222-222222222222",
      status: "queued",
      projectId: "proj-1",
      targetId: "elem-img-1",
      baseRevision: 1,
    });

    const mockGetJobStatus = vi.fn().mockResolvedValue({
      jobId: "22222222-2222-4222-8222-222222222222",
      status: "succeeded",
      projectId: "proj-1",
      targetId: "elem-img-1",
      baseRevision: 1,
      resultAssetId: "33333333-3333-4333-8333-333333333333",
      assetUrl: "/api/v1/assets/33333333-3333-4333-8333-333333333333",
      createdAt: "2026-10-02T10:00:00Z",
      updatedAt: "2026-10-02T10:00:02Z",
    });

    const mockImageAPI = {
      uploadAsset: vi.fn(),
      generateImage: mockGenerateImage,
      getJobStatus: mockGetJobStatus,
    };

    const onApplied = vi.fn();

    render(
      <ImageGenerationPanel
        userId="user-a" artifactId={null} sessionEpoch={0}
        projectId="proj-1"
        targetElement={targetEl}
        baseRevision={1}
        persistence={persistence}
        api={mockImageAPI}
        onApplied={onApplied}
      />
    );

    const textarea = screen.getByPlaceholderText(/Mô tả hình ảnh muốn sinh/i);
    fireEvent.change(textarea, { target: { value: "A futuristic diagram" } });

    const submitBtn = screen.getByRole("button", { name: /Sinh ảnh mới/i });
    fireEvent.click(submitBtn);

    await waitFor(() => {
      expect(mockGenerateImage).toHaveBeenCalledWith(
        "proj-1",
        expect.objectContaining({
          targetId: "elem-img-1",
          baseRevision: 1,
          prompt: "A futuristic diagram",
        }),
        expect.any(AbortSignal)
      );
    });

    await waitFor(() => {
      expect(screen.getByRole("status").textContent).toContain("Ảnh sẵn sàng");
    });

    const applyBtn = screen.getByRole("button", { name: /Gắn vào phần tử/i });
    fireEvent.click(applyBtn);

    await waitFor(() => {
      expect(onApplied).toHaveBeenCalledWith("33333333-3333-4333-8333-333333333333");
    });

    const updatedDraft = persistence.snapshot().draft;
    const imgEl = updatedDraft?.elements.find((e) => e.id === "elem-img-1") as ImageElement;
    expect(imgEl.assetId).toBe("33333333-3333-4333-8333-333333333333");
  });

  it("enhances prompt using AI and allows undoing back to original prompt", async () => {
    const api = createMockDocumentAPI();
    const persistence = new DocumentPersistence("proj-1", api);
    await persistence.load();

    const mockEnhancePrompt = vi.fn().mockResolvedValue({
      originalPrompt: "kính hiển vi",
      enhancedPrompt: "A detailed 2D flat vector infographic of a microscope",
    });

    const mockImageAPI = {
      uploadAsset: vi.fn(),
      generateImage: vi.fn(),
      getJobStatus: vi.fn(),
      enhancePrompt: mockEnhancePrompt,
    };

    render(
      <ImageGenerationPanel
        userId="user-a" artifactId={null} sessionEpoch={0}
        projectId="proj-1"
        targetElement={sampleDoc.elements[0] as ImageElement}
        baseRevision={1}
        persistence={persistence}
        api={mockImageAPI}
      />
    );

    const textarea = screen.getByPlaceholderText(/Mô tả hình ảnh muốn sinh/i) as HTMLTextAreaElement;
    fireEvent.change(textarea, { target: { value: "kính hiển vi" } });

    const enhanceBtn = screen.getByRole("button", { name: /Tối ưu với AI/i });
    fireEvent.click(enhanceBtn);

    await waitFor(() => {
      expect(mockEnhancePrompt).toHaveBeenCalledWith("proj-1", "kính hiển vi", expect.any(AbortSignal));
    });

    await waitFor(() => {
      expect(textarea.value).toBe("A detailed 2D flat vector infographic of a microscope");
      expect(screen.getByText(/Đã tối ưu bằng AI/i)).toBeTruthy();
    });

    // Test undo functionality
    const undoBtn = screen.getByRole("button", { name: /Hoàn tác prompt gốc/i });
    fireEvent.click(undoBtn);

    expect(textarea.value).toBe("kính hiển vi");
    expect(screen.queryByText(/Đã tối ưu bằng AI/i)).toBeNull();
  });

  it("binds editor quotes to the current artifact, frame and prompt, retaining the signed request on uncertain retry", async () => {
    const projectId = sampleDoc.documentId;
    const artifactId = "11111111-1111-4111-8111-111111111111";
    const billing = { paymentEnvironment: "sandbox", topupsEnabled: true, spendingEnabled: true };
    const quotes: unknown[] = [];
    const jobs: unknown[] = [];
    vi.stubGlobal("fetch", async (url: string, options: RequestInit) => {
      if (url.endsWith("/capabilities")) return Response.json({
        providerMode: "real", imageGeneration: { available: true, providerMode: "real" }, billing,
      });
      if (url.endsWith("/billing/account")) return Response.json({
        ...billing, available: 1000, held: 0, minTopupVnd: 10000, maxTopupVnd: 5000000,
      });
      if (url.endsWith("/billing/quotes")) {
        quotes.push(JSON.parse(String(options.body)));
        return Response.json({
          projectId, operation: "generate", model: "gpt-image-2", size: "1024x1024", quality: "low",
          quoteToken: "quote-" + quotes.length, totalCredits: 500, units: 1, priceVersion: "v1",
          expiresAt: new Date(Date.now() + 300000), pricingAsOf: new Date(),
          lines: [{ index: 1, credits: 500, baseVnd: 500, editSurchargeVnd: 0,
            referenceCount: 0, promptTokensEstimated: 5, promptSurchargeVnd: 0 }],
        });
      }
      if (url.endsWith("/artifacts/" + artifactId + "/images/generate")) {
        jobs.push(JSON.parse(String(options.body)));
        if (jobs.length === 1) throw new TypeError("Lost response");
        return Response.json({
          jobId: "22222222-2222-4222-8222-222222222222", projectId, artifactId, targetId: "elem-img-1",
          status: "succeeded", baseRevision: 1, resultAssetId: "33333333-3333-4333-8333-333333333333",
          creditCharge: { state: "captured", reservedCredits: 500, chargedCredits: 480 },
        });
      }
      return Response.json({}, { status: 404 });
    });
    sessionIdentity.begin("user-a");
    try {
      const persistence = new DocumentPersistence(projectId, createMockDocumentAPI());
      await persistence.load();
      render(<ImageGenerationPanel userId="user-a" sessionEpoch={sessionIdentity.getSnapshot().epoch}
        projectId={projectId} artifactId={artifactId} targetElement={sampleDoc.elements[0] as ImageElement}
        baseRevision={1} persistence={persistence} api={createImageAPI(createArtifactFetch(projectId, artifactId))} />);
      const prompt = screen.getByRole("textbox");
      fireEvent.change(prompt, { target: { value: "  City  " } });
      const submit = await screen.findByRole("button", { name: /Sinh ảnh mới.*500/ }, { timeout: 2500 });
      expect(quotes).toEqual([{ operation: "generate", projectId, artifactId,
        targetId: "elem-img-1", prompt: "City", size: "1024x1024", quality: "low", baseRevision: 1 }]);
      fireEvent.change(prompt, { target: { value: "Countryside" } });
      expect((submit as HTMLButtonElement).disabled).toBe(true);
      await waitFor(() => expect((submit as HTMLButtonElement).disabled).toBe(false), { timeout: 2500 });
      fireEvent.click(submit);
      const retry = await screen.findByRole("button", { name: /Thử lại.*cùng Key/ });
      fireEvent.change(prompt, { target: { value: "This is a different request" } });
      fireEvent.click(retry);
      await screen.findByText(/480/);
      expect(jobs).toHaveLength(2);
      expect(jobs[0]).toMatchObject({ prompt: "Countryside", quoteToken: "quote-2" });
      expect(jobs[1]).toEqual(jobs[0]);
    } finally {
      cleanup();
      vi.unstubAllGlobals();
      sessionIdentity.end();
    }
  });
});

