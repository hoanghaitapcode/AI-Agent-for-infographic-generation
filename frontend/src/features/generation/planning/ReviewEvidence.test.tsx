import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { renderWithI18n as render } from "@/i18n/testing";
import { GuidedPanel } from "./GuidedPanel";
import type { PrintItem, SaveOutlineDraftRequest } from "./api";

const api = vi.hoisted(() => ({
  workspace: vi.fn(), source: vi.fn(), brief: vi.fn(), analysis: vi.fn(), outline: vi.fn(),
  createSource: vi.fn(), preview: vi.fn(), saveOutlineDraft: vi.fn(), jobs: vi.fn(), analyse: vi.fn(),
}));
vi.mock("./api", () => ({planningApi: () => api}));
vi.mock("@/features/auth/api", () => ({getMe: async () => ({id: "owner"})}));

afterEach(() => {
  cleanup();
  sessionStorage.clear();
  vi.resetAllMocks();
});

const scope = {projectId: "p", artifactId: "a"};
const refs = {...scope, sourceId: "s", analysisId: "analysis", briefId: "b", directionId: null, directionSetId: null};
const workspace = {...refs, version: 2, outlineId: "original", approvedOutlineId: null};
const prompt = "Câu lạc bộ Real Madrid";
const brief = {audience: "Fans", goal: "guide", contentLanguage: "vi", mustKeepNotes: [], desiredPageCount: "auto", detail: "standard"};
const club: PrintItem = {
  id: "club", text: prompt, origin: "source", unitIds: ["club"], preservedFactIds: [],
  evidence: [{sourceId: "s", quote: prompt, start: 0, end: prompt.length}],
};
const ai: PrintItem = {id: "ai", text: "Sân nhà tại Madrid", origin: "ai_enriched", unitIds: [], preservedFactIds: []};

function draft(second: PrintItem) {
  return {
    brief: {...brief, topic: prompt, mainMessage: prompt}, schemaVersion: "structured-v2",
    pagePlan: {budget: 650, pageCount: 1, reason: "One page"},
    pages: [{id: "p1", title: "Real Madrid", sections: [{
      id: "s1", text: "", heading: "", origin: "source", unitIds: ["club"], preservedFactIds: [], textLabels: [club, second],
    }]}],
  };
}

function openReview() {
  const outline = {...refs, id: "original", contentHash: "reviewed", status: "draft", ...draft(ai)};
  api.jobs.mockResolvedValue({items: []});
  api.workspace.mockResolvedValue({workspace, articlePlanning: {enabled: true, schemaVersion: 1}});
  api.source.mockResolvedValue({source: {...scope, id: "s", text: prompt}});
  api.brief.mockResolvedValue({brief: {...brief, ...scope, id: "b"}});
  api.analysis.mockResolvedValue({analysis: {
    ...refs, id: "analysis", topic: prompt, mainMessage: prompt, contentInput: {prompt, sourceId: null, overrides: {}},
    units: [{id: "club", text: prompt, priority: "required", facts: [], evidence: club.evidence}],
    evaluation: {brief, decision: "enrich", reason: "More details", origins: {
      topic: "prompt", mainMessage: "inferred", goal: "inferred", audience: "inferred", contentLanguage: "inferred",
    }},
  }});
  api.outline.mockResolvedValue({outline, issues: []});
  api.saveOutlineDraft.mockImplementation(async ({content}: SaveOutlineDraftRequest) => ({
    workspace: {...workspace, version: 3, outlineId: "saved"}, outline: {...outline, ...content, id: "saved"}, issues: [],
  }));
  render(<GuidedPanel {...scope} locale="vi" prompt={prompt} flush={async () => true} locked={false} onState={vi.fn()} />);
}

async function save() {
  fireEvent.click(screen.getByRole("button", {name: "Lưu bản nháp"}));
  await waitFor(() => expect(api.saveOutlineDraft).toHaveBeenCalledTimes(1));
  expect(api.analyse).not.toHaveBeenCalled();
  const request: SaveOutlineDraftRequest = api.saveOutlineDraft.mock.calls[0][0];
  return request.content;
}

it("RM-01 removes an AI suggestion while preserving the source label and its evidence on save", async () => {
  openReview();
  const suggestion = await screen.findByLabelText(/AI bổ sung/);
  expect(suggestion).toBe(screen.getByDisplayValue(ai.text));
  fireEvent.click(screen.getByRole("button", {name: "Xóa nhãn chữ 2"}));
  expect(screen.queryByDisplayValue(ai.text)).toBeNull();
  const saved = await save();
  expect(saved.pages[0].sections[0].textLabels).toEqual([club]);
  expect(JSON.stringify(saved)).not.toContain(ai.text);
});

it("RM-06 previews the AI replacement and saves only the selected stadium with evidence", async () => {
  openReview();
  const stadium = {...club, id: "stadium", text: "Santiago Bernabéu", unitIds: ["stadium"],
    evidence: [{sourceId: "extra", quote: "Santiago Bernabéu", start: 0, end: 17}]};
  const other = {...club, id: "other", text: "Áo trắng", unitIds: ["other"],
    evidence: [{sourceId: "extra", quote: "Áo trắng", start: 19, end: 27}]};
  const text = [stadium.text, other.text, prompt].join(". ");
  const supplement = {sourceId: "extra", selectedUnitIds: ["stadium"]};
  const preview = {suggestions: [stadium, other], duplicates: [prompt], issues: []};
  api.createSource.mockResolvedValue({source: {...scope, id: "extra", text}});
  api.preview.mockResolvedValueOnce({...preview, content: draft(ai)})
    .mockResolvedValueOnce({...preview, content: {...draft(stadium), supplement}});

  fireEvent.click(await screen.findByText("Chia lại trang hoặc bổ sung nguồn"));
  fireEvent.change(screen.getByLabelText(/Nguồn bổ sung/i), {target: {value: text}});
  fireEvent.click(screen.getByText("Xem trước"));
  expect(await screen.findByText(/Đã bỏ qua ý trùng.*Real Madrid/)).toBeTruthy();
  expect(screen.queryByRole("checkbox", {name: /Câu lạc bộ Real Madrid/})).toBeNull();
  fireEvent.click(screen.getByRole("checkbox", {name: /Santiago Bernabéu/}));
  expect(await screen.findByText(/Thay ý AI.*Sân nhà tại Madrid/)).toBeTruthy();
  expect(api.preview).toHaveBeenLastCalledWith("original", {pageCount: 1, ...supplement});
  expect(screen.getByRole("checkbox", {name: /Áo trắng/, checked: false})).toBeTruthy();
  fireEvent.click(screen.getByText("Áp dụng vào bản nháp"));
  const saved = await save();
  expect(saved.supplement).toEqual(supplement);
  expect(saved.pages.flatMap(page => page.sections.flatMap(section => section.textLabels))).toEqual([club, stadium]);
});
