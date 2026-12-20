import { cleanup, fireEvent, screen, within } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { renderWithI18n as render } from "@/i18n/testing";
import { OutlineEditorPanel } from "./OutlineEditorPanel";
import type { Analysis, Outline, OutlineDraftContent } from "./api";

afterEach(cleanup);

const sampleAnalysis: Analysis = {
  projectId: "11111111-1111-4111-8111-111111111111",
  artifactId: "22222222-2222-4222-8222-222222222222",
  id: "33333333-3333-4333-8333-333333333333",
  sourceId: "44444444-4444-4444-8444-444444444444",
  briefId: "55555555-5555-4555-8555-555555555555",
  createdAt: "2026-11-14T00:00:00Z",
  topic: "Phân loại rác",
  mainMessage: "Bảo vệ môi trường",
  units: [
    {
      id: "u-sort",
      text: "Phân loại rác tại nguồn",
      kind: "instruction",
      priority: "required",
      evidence: [],
      facts: [{ id: "f-120", literal: "120 hộ", evidence: { sourceId: "44444444-4444-4444-8444-444444444444", start: 0, end: 6, quote: "120 hộ" } }],
    },
    {
      id: "u-drop",
      text: "Mang rác tới điểm thu gom",
      kind: "instruction",
      priority: "required",
      evidence: [],
      facts: [],
    },
  ],
  ambiguities: [{ id: "amb-1", message: "Thời gian thu gom chưa rõ", unitIds: ["u-drop"] }],
  unmetMustKeepNotes: [0],
  provider: {
    mode: "mock",
    model: "mock-model",
    promptVersion: "s4-v1",
    calls: 1,
    inputTokens: 100,
    outputTokens: 200,
  },
};

const sampleDraft: OutlineDraftContent = {
  pages: [
    {
      id: "page-1",
      title: "Trang 1: Hướng dẫn phân loại",
      sections: [
        {
          id: "s1",
          heading: "Bước 1",
          text: "Có 120 hộ tham gia phân loại rác.",
          unitIds: ["u-sort"],
          preservedFactIds: ["f-120"],
          origin: "source",
        },
        {
          id: "s2",
          heading: "Bước 2",
          text: "Mang tới điểm thu gom đúng giờ.",
          unitIds: ["u-drop"],
          preservedFactIds: [],
          origin: "user",
        },
      ],
    },
  ],
};

const sampleOutline: Outline = {
  id: "77777777-7777-4777-8777-777777777777",
  projectId: "11111111-1111-4111-8111-111111111111",
  artifactId: "22222222-2222-4222-8222-222222222222",
  createdAt: "2026-11-14T00:00:00Z",
  status: "draft",
  contentHash: "hash-1",
  sourceId: "44444444-4444-4444-8444-444444444444",
  briefId: "55555555-5555-4555-8555-555555555555",
  analysisId: "33333333-3333-4333-8333-333333333333",
  directionSetId: "66666666-6666-4666-8666-666666666666",
  directionId: "dir-1",
  style: "friendly",
  palette: "green",
  pages: sampleDraft.pages,
  requiredUnitIds: ["u-sort", "u-drop"],
  omittedUnits: [],
  repetitions: [],
  acknowledgments: [],
};

it("renders pages, sections, copy counter, and origin badges", () => {
  render(
    <OutlineEditorPanel
      outlineDraft={sampleDraft}
      activeOutline={sampleOutline}
      candidateOutline={null}
      outlineIssues={[]}
      analysis={sampleAnalysis}
      disabled={false}
      busy={false}
      outlineWaiting={false}
      outlineDirty={false}
      onGenerateOutline={vi.fn()}
      onSaveDraft={vi.fn().mockResolvedValue(true)}
      onApprove={vi.fn().mockResolvedValue(true)}
      onUpdateTitle={vi.fn()}
      onAddPage={vi.fn()}
      onRemovePage={vi.fn()}
      onMovePage={vi.fn()}
      onAddSection={vi.fn()}
      onRemoveSection={vi.fn()}
      onMoveSection={vi.fn()}
      onUpdateSection={vi.fn()}
    />
  );

  // Check title
  expect(screen.getByDisplayValue("Trang 1: Hướng dẫn phân loại")).toBeDefined();
  // Check headings
  expect(screen.getByDisplayValue("Bước 1")).toBeDefined();
  expect(screen.getByDisplayValue("Bước 2")).toBeDefined();
  // Check fact literal tag
  expect(screen.getByText("120 hộ")).toBeDefined();
  // Check origin badges (one source, one user)
  expect(screen.getByText("Từ nguồn")).toBeDefined();
  expect(screen.getByText("Người dùng")).toBeDefined();
  // Check copy counter
  expect(screen.getByText(/\d+ \/ 1200 ký tự/)).toBeDefined();
});

it("calls editing callbacks when user changes title, adds section, or adds page", () => {
  const onUpdateTitle = vi.fn();
  const onAddSection = vi.fn();
  const onAddPage = vi.fn();

  render(
    <OutlineEditorPanel
      outlineDraft={sampleDraft}
      activeOutline={sampleOutline}
      candidateOutline={null}
      outlineIssues={[]}
      analysis={sampleAnalysis}
      disabled={false}
      busy={false}
      outlineWaiting={false}
      outlineDirty={true}
      onGenerateOutline={vi.fn()}
      onSaveDraft={vi.fn().mockResolvedValue(true)}
      onApprove={vi.fn().mockResolvedValue(true)}
      onUpdateTitle={onUpdateTitle}
      onAddPage={onAddPage}
      onRemovePage={vi.fn()}
      onMovePage={vi.fn()}
      onAddSection={onAddSection}
      onRemoveSection={vi.fn()}
      onMoveSection={vi.fn()}
      onUpdateSection={vi.fn()}
    />
  );

  const titleInput = screen.getByDisplayValue("Trang 1: Hướng dẫn phân loại");
  fireEvent.change(titleInput, { target: { value: "Tiêu đề mới" } });
  expect(onUpdateTitle).toHaveBeenCalledWith("page-1", "Tiêu đề mới");

  const addSecBtn = screen.getByText("Thêm mục");
  fireEvent.click(addSecBtn);
  expect(onAddSection).toHaveBeenCalledWith("page-1");

  const addPageBtn = screen.getByText("Thêm ảnh");
  fireEvent.click(addPageBtn);
  expect(onAddPage).toHaveBeenCalled();
});

it("shows approval review dialog and requires acknowledgments before approving", async () => {
  const onApprove = vi.fn().mockResolvedValue(true);

  render(
    <OutlineEditorPanel
      outlineDraft={sampleDraft}
      activeOutline={sampleOutline}
      candidateOutline={null}
      outlineIssues={[]}
      analysis={sampleAnalysis}
      disabled={false}
      busy={false}
      outlineWaiting={false}
      outlineDirty={false}
      onGenerateOutline={vi.fn()}
      onSaveDraft={vi.fn().mockResolvedValue(true)}
      onApprove={onApprove}
      onUpdateTitle={vi.fn()}
      onAddPage={vi.fn()}
      onRemovePage={vi.fn()}
      onMovePage={vi.fn()}
      onAddSection={vi.fn()}
      onRemoveSection={vi.fn()}
      onMoveSection={vi.fn()}
      onUpdateSection={vi.fn()}
    />
  );

  const approveBtn = screen.getByText("Duyệt dàn ý");
  fireEvent.click(approveBtn);

  // Review modal should be visible
  const review = within(screen.getByRole("dialog", { name: "Xác nhận duyệt dàn ý" }));
  const confirmBtn = review.getByRole("button", { name: "Xác nhận duyệt" });

  // Since hasUserOrigin, hasAmbiguities, and hasUnmetNotes are present, checkboxes exist
  const customCheckbox = screen.getByLabelText(/Tôi xác nhận các mục do người dùng/);
  const ambCheckbox = screen.getByLabelText(/Tôi xác nhận đã xem và chấp nhận các điểm mơ hồ/);
  const unmetCheckbox = screen.getByLabelText(/Tôi xác nhận các yêu cầu cần giữ/);

  // Initially confirm is disabled because acknowledgments are not checked
  expect(confirmBtn.closest("button")?.disabled).toBe(true);

  // Check all 3 acknowledgments
  fireEvent.click(customCheckbox);
  fireEvent.click(ambCheckbox);
  fireEvent.click(unmetCheckbox);

  // Now confirm button should be enabled!
  expect(confirmBtn.closest("button")?.disabled).toBe(false);

  // Click confirm approval
  fireEvent.click(confirmBtn);
  expect(onApprove).toHaveBeenCalledWith(["custom_content", "ambiguities", "unmet_notes"]);
});

it("shows the supplemental quote and source ID on a saved section", () => {
  const draft = structuredClone(sampleDraft);
  draft.schemaVersion = "structured-v2";
  const section = draft.pages[0].sections[0];
  section.unitIds = ["extra-unit"];
  section.textLabels = [{ id:"extra", text:"Edited", origin:"user_edited", unitIds:section.unitIds, preservedFactIds:[],
    evidence:[{sourceId:"extra-source", quote:"Original quote", start:0, end:14}] }];
  render(
    <OutlineEditorPanel
      outlineDraft={draft}
      activeOutline={sampleOutline}
      candidateOutline={null}
      outlineIssues={[]}
      analysis={sampleAnalysis}
      disabled={false}
      busy={false}
      outlineWaiting={false}
      outlineDirty={false}
      onGenerateOutline={vi.fn()}
      onSaveDraft={vi.fn().mockResolvedValue(true)}
      onApprove={vi.fn().mockResolvedValue(true)}
      onUpdateTitle={vi.fn()}
      onAddPage={vi.fn()}
      onRemovePage={vi.fn()}
      onMovePage={vi.fn()}
      onAddSection={vi.fn()}
      onRemoveSection={vi.fn()}
      onMoveSection={vi.fn()}
      onUpdateSection={vi.fn()}
    />
  );


  expect(screen.getByText("Original quote")).toBeDefined();
  expect(screen.getByText(/extra-source/)).toBeDefined();
});

function reviewDraft() {
  const analysis = structuredClone(sampleAnalysis);
  analysis.units[0].evidence = [analysis.units[0].facts[0].evidence];
  const draft = structuredClone(sampleDraft);
  draft.schemaVersion = "structured-v2";
  const [first, second] = draft.pages[0].sections;
  draft.pages[0].sections = [second];
  draft.pages.push({ id: "p2", title: "Kết quả", sections: [first] });
  first.textLabels = [{
    id: "l1", origin: "user_edited", text: "Số hộ", evidence: analysis.units[0].evidence,
    unitIds: ["u-sort"], preservedFactIds: ["f-120"],
  }];
  first.text = "";
  const onUpdateSection = vi.fn();
  render(<OutlineEditorPanel contentFirst analysis={analysis} outlineDraft={draft} activeOutline={sampleOutline}
    candidateOutline={null} outlineIssues={[]} disabled={false} busy={false} outlineDirty outlineWaiting={false}
    onGenerateOutline={vi.fn()} onSaveDraft={vi.fn()} onApprove={vi.fn()} onUpdateTitle={vi.fn()}
    onAddPage={vi.fn()} onRemovePage={vi.fn()} onMovePage={vi.fn()} onAddSection={vi.fn()}
    onRemoveSection={vi.fn()} onMoveSection={vi.fn()} onUpdateSection={onUpdateSection} />);
  return onUpdateSection;
}

it("locates a lost literal on the moved section and distinguishes a requirement without evidence", () => {
  reviewDraft();
  const page = within(screen.getByRole("article", { name: "Ảnh 2" }));
  expect(page.getByText(/Thiếu dữ kiện.*120 hộ/)).toBeDefined();
  expect(screen.getByText(/Chưa có nguồn.*Mang rác/)).toBeDefined();
  expect(screen.getByText(/Ảnh 2 · Bước 1/)).toBeDefined();
  expect(screen.getByText("Lưu bản nháp").closest("button")?.disabled).toBe(false);
});

it("removes a line independently and adds an unverified dialogue with no source links", () => {
  const update = reviewDraft();
  const page = within(screen.getByRole("article", { name: "Ảnh 2" }));
  expect(page.getAllByText(/Chưa xác minh/).length).toBeGreaterThan(0);
  fireEvent.click(page.getByRole("button", { name: "Xóa nhãn chữ 1" }));
  expect(update).toHaveBeenCalledWith("p2", "s1", expect.objectContaining({ textLabels: [] }));
  fireEvent.click(page.getByRole("button", { name: "Thêm lời thoại" }));
  expect(update).toHaveBeenCalledWith("p2", "s1", expect.objectContaining({
    dialogues: [{ id: expect.any(String), text: "", origin: "user_edited", unitIds: [], preservedFactIds: [] }],
  }));
});
