import { render, screen, fireEvent, waitFor, cleanup } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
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
        projectId="proj-1"
        targetElement={null}
        baseRevision={1}
        persistence={persistence}
      />
    );

    expect(screen.getByText(/Chọn một phần tử hình ảnh/i)).toBeTruthy();
  });

  it("renders panel with mock provider label and target element info", async () => {
    const api = createMockDocumentAPI();
    const persistence = new DocumentPersistence("proj-1", api);
    await persistence.load();

    const targetEl = sampleDoc.elements[0] as ImageElement;

    render(
      <ImageGenerationPanel
        projectId="proj-1"
        targetElement={targetEl}
        baseRevision={1}
        persistence={persistence}
      />
    );

    expect(screen.getByText(/Provider: Mock Generator/i)).toBeTruthy();
    expect(screen.getByText("elem-img-1")).toBeTruthy();
    expect(screen.getByText("r1")).toBeTruthy();
  });

  it("submits prompt, polls job status, and applies result to element", async () => {
    const docApi = createMockDocumentAPI();
    const persistence = new DocumentPersistence("proj-1", docApi);
    await persistence.load();

    const targetEl = sampleDoc.elements[0] as ImageElement;

    const mockGenerateImage = vi.fn().mockResolvedValue({
      jobId: "job-100",
      status: "queued",
      projectId: "proj-1",
      targetId: "elem-img-1",
      baseRevision: 1,
    });

    const mockGetJobStatus = vi.fn().mockResolvedValue({
      jobId: "job-100",
      status: "succeeded",
      projectId: "proj-1",
      targetId: "elem-img-1",
      baseRevision: 1,
      resultAssetId: "asset-generated-999",
      assetUrl: "/api/v1/assets/asset-generated-999",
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
        undefined
      );
    });

    await waitFor(() => {
      expect(screen.getByText(/SUCCEEDED/i)).toBeTruthy();
    });

    const applyBtn = screen.getByRole("button", { name: /Gắn vào phần tử/i });
    fireEvent.click(applyBtn);

    await waitFor(() => {
      expect(onApplied).toHaveBeenCalledWith("asset-generated-999");
    });

    const updatedDraft = persistence.snapshot().draft;
    const imgEl = updatedDraft?.elements.find((e) => e.id === "elem-img-1") as ImageElement;
    expect(imgEl.assetId).toBe("asset-generated-999");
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
      expect(mockEnhancePrompt).toHaveBeenCalledWith("proj-1", "kính hiển vi");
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
});

