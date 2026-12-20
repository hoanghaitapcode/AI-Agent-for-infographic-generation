import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { renderWithI18n as render } from "@/i18n/testing";
import { GuidedPanel } from "./GuidedPanel";
import { APIError } from "@/lib/api/client";

const api = vi.hoisted(() => ({
  workspace: vi.fn(), source: vi.fn(), brief: vi.fn(), analysis: vi.fn(), outline: vi.fn(),
  approveOutline: vi.fn(), saveOutlineDraft: vi.fn(), analyse: vi.fn(), bind: vi.fn(), enqueueOutline: vi.fn(),
  job: vi.fn(), jobs: vi.fn().mockResolvedValue({items:[]}),
}));
vi.mock("./api", () => ({planningApi: () => api}));
vi.mock("@/features/auth/api", () => ({getMe: async () => ({id:"owner"})}));

afterEach(() => {
  cleanup();
  sessionStorage.clear();
  vi.restoreAllMocks();
  vi.resetAllMocks();
  api.jobs.mockResolvedValue({items:[]});
});

const scope = {projectId:"p", artifactId:"a"};
const refs = {sourceId:"s", analysisId:"analysis", briefId:"b", directionId:null, directionSetId:null};
const workspace = {...scope, ...refs, version:2, outlineId:"original", approvedOutlineId:null};
const brief = {audience:"Fans", goal:"guide", contentLanguage:"en", mustKeepNotes:[], desiredPageCount:"auto", detail:"standard"};
const analysis = {...scope, ...refs, id:"analysis", topic:"Sport", mainMessage:"Game", contentInput:{prompt:"Game",sourceId:null,overrides:{}},
  units:[], evaluation:{brief, decision:"enrich", reason:"More details", origins:{topic:"prompt",mainMessage:"inferred",goal:"inferred",audience:"inferred",contentLanguage:"inferred"}}};
const line = {id:"line",text:"Kick-off",origin:"source",unitIds:[],preservedFactIds:[]};
const outline = {...scope,...refs,id:"original",contentHash:"reviewed",status:"draft",brief:{...brief,topic:"Sport",mainMessage:"Game"},schemaVersion:"structured-v2",pagePlan:{budget:650,pageCount:1,reason:"One page"},
  pages:[{id:"p1", title:"Sport", sections:[{...line,id:"s1",text:"",heading:"",textLabels:[line]}]}]};

it("restores deleted required and supplementary lines and shows covered note locations", async () => {
  const item = (id:string,text:string) => ({...line,id,text,unitIds:[id],
    evidence:[{sourceId:id,quote:text,start:0,end:text.length}]});
  const required = item("unit","Madrid");
  const extra = item("extra","Santiago Bernabéu");
  open();
  api.analysis.mockResolvedValue({analysis:{...analysis,units:[{id:"unit",text:"Madrid",priority:"required",facts:[],evidence:required.evidence}]}});
  api.outline.mockResolvedValue({outline:{...outline,sourceItems:[required,extra],
    brief:{...outline.brief,mustKeepNotes:["Bernabéu"]}},issues:[]});
  expect(await screen.findByText("Thiếu ý bắt buộc: Bernabéu")).toBeTruthy();
  for (const text of ["Madrid","Bernabéu"]) {
    fireEvent.click(screen.getByRole("button",{name:"Khôi phục từ nguồn · "+text}));
  }
  const row = screen.getByText("Bernabéu",{selector:"p"}).parentElement!;
  expect(row.querySelector("a")?.textContent).toMatch(/Ảnh 1 · 3/);
  expect(row.querySelector("details")?.textContent).toContain("Santiago Bernabéu");
  expect(screen.getByDisplayValue("Madrid")).toBeTruthy();
});

function open(prompt = "Game") {
  api.workspace.mockResolvedValue({workspace,articlePlanning:{enabled:true,schemaVersion:1}});
  api.source.mockResolvedValue({source:{...scope,id:"s",text:"Game"}});
  api.brief.mockResolvedValue({brief:{...brief,...scope,id:"b"}});
  api.analysis.mockResolvedValue({analysis});
  api.outline.mockResolvedValue({outline,issues:[]});
  const onState = vi.fn();
  const view = render(<GuidedPanel {...scope} locale="vi" prompt={prompt} flush={async () => true} locked={false} onState={onState}/>);
  return {...view,onState};
}

it("saves a changed goal alongside the working text without analysing again", async () => {
  const {onState} = open();
  const goal = await screen.findByLabelText("Mục đích");
  fireEvent.change(goal,{target:{value:"summarize"}});
  expect(onState).toHaveBeenLastCalledWith({dirty:true,busy:false});
  fireEvent.change(screen.getByDisplayValue("Kick-off"),{target:{value:"Half time"}});
  api.saveOutlineDraft.mockImplementation(async ({content}) => ({
    workspace:{...workspace,version:3,outlineId:"saved"},outline:{...outline,...content,id:"saved"},issues:[]
  }));
  fireEvent.click(screen.getByRole("button",{name:"Lưu bản nháp"}));
  await waitFor(() => expect(onState).toHaveBeenLastCalledWith({dirty:false,busy:false}));
  expect(api.saveOutlineDraft).toHaveBeenCalledWith(expect.objectContaining({
    baseWorkspaceVersion:2,parentOutlineId:"original",idempotencyKey:expect.any(String),
    content:expect.objectContaining({brief:{...outline.brief,goal:"summarize"}})
  }));
  expect(screen.getByDisplayValue("Half time")).toBeTruthy();
  expect(api.analyse).not.toHaveBeenCalled();
});

it("requires confirmation of edited lines before approving a saved revision without a design", async () => {
  open();
  const edited = {...line,origin:"user_edited",text:"Second half"};
  const saved = {...outline,pages:[{...outline.pages[0],sections:[{...outline.pages[0].sections[0],textLabels:[edited]}]}]};
  api.outline.mockResolvedValue({outline:saved,issues:[]});
  api.approveOutline.mockResolvedValue({outline:{...saved,status:"approved",acknowledgments:["custom_content"]},issues:[],
    workspace:{...workspace,version:3,approvedOutlineId:"original"}});
  fireEvent.click(await screen.findByRole("button",{name:"Duyệt dàn ý"}));
  expect(screen.getByRole("dialog").textContent).toContain("Second half");
  const confirm = screen.getByRole("button",{name:"Xác nhận duyệt"});
  expect(confirm.hasAttribute("disabled")).toBe(true);
  fireEvent.click(screen.getByRole("checkbox",{name:/Tôi xác nhận các mục/}));
  fireEvent.click(confirm);
  expect(await screen.findByText("Đã duyệt nội dung")).toBeTruthy();
  expect(api.approveOutline).toHaveBeenCalledWith("original",{
    baseWorkspaceVersion:2,contentHash:"reviewed",acknowledgments:["custom_content"],idempotencyKey:expect.any(String)
  });
  fireEvent.change(screen.getByDisplayValue("Fans"),{target:{value:"Players"}});
  expect(screen.queryByText("Đã duyệt nội dung")).toBeNull();
  expect(screen.getByText("Nội dung đã thay đổi. Hãy lưu và duyệt lại.")).toBeTruthy();
  expect(screen.getByRole("button",{name:"Duyệt dàn ý"}).hasAttribute("disabled")).toBe(true);
});

it("retries the same approval after a lost response and requires a reload on stale content", async () => {
  open();
  api.approveOutline.mockRejectedValueOnce(new Error("offline"))
    .mockRejectedValueOnce(new APIError(409,"content_hash_mismatch","Changed"));
  fireEvent.click(await screen.findByRole("button",{name:"Duyệt dàn ý"}));
  fireEvent.click(screen.getByRole("button",{name:"Xác nhận duyệt"}));
  await screen.findByText(/Chưa duyệt được dàn ý/);
  fireEvent.click(screen.getByRole("button",{name:"Xác nhận duyệt"}));
  await waitFor(() => expect(api.approveOutline).toHaveBeenCalledTimes(2));
  expect(api.approveOutline.mock.calls[1]).toEqual(api.approveOutline.mock.calls[0]);
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(screen.getByRole("button",{name:"Duyệt dàn ý"}).hasAttribute("disabled")).toBe(true);
  fireEvent.click(screen.getByRole("button",{name:"Tải bản đã lưu"}));
  expect((await screen.findByRole("button",{name:"Duyệt dàn ý"})).hasAttribute("disabled")).toBe(false);
});

function stageProposal() {
  const job = { ...scope,baseWorkspaceVersion:2,status:"succeeded" };
  api.analyse.mockResolvedValue({job:{id:"j1"}});
  api.job.mockResolvedValueOnce({job:{...job,id:"j1",kind:"analysis",result:{resourceType:"analysis",id:"analysis"}}})
    .mockResolvedValueOnce({job:{...job,id:"j2",kind:"outline",inputRefs:refs,result:{resourceType:"outline",id:"proposal"}}});
  api.enqueueOutline.mockResolvedValue({job:{id:"j2"}});
  api.outline.mockResolvedValue({outline:{...outline,id:"proposal"},issues:[]});
  fireEvent.click(screen.getByRole("button",{name:"Phân tích lại"}));
}

it("keeps the manual text and audience when a new suggestion is discarded", async () => {
  open();
  fireEvent.change(await screen.findByDisplayValue("Kick-off"),{target:{value:"Half time"}});
  fireEvent.change(screen.getByLabelText("Đối tượng"),{target:{value:"Players"}});
  stageProposal();
  fireEvent.click(await screen.findByRole("button",{name:"Bỏ đề xuất"}));
  expect(screen.getByDisplayValue("Players")).toBeTruthy();
  expect(screen.getByDisplayValue("Half time")).toBeTruthy();
  expect(api.analyse).toHaveBeenCalledWith(expect.objectContaining({overrides:{audience:"Players"}}));
  expect(api.bind).not.toHaveBeenCalled();
});

it("keeps audience, goal and edited text when an older prompt's analysis returns late", async () => {
  const prompt = "Bóng đá cho học sinh";
  const {rerender,onState} = open(prompt);
  api.analysis.mockResolvedValue({analysis:{...analysis,contentInput:{...analysis.contentInput,prompt},
    evaluation:{...analysis.evaluation,brief:{...brief,audience:"học sinh"},origins:{...analysis.evaluation.origins,audience:"prompt"}}}});
  api.outline.mockResolvedValue({outline:{...outline,brief:{...outline.brief,audience:"học sinh"}},issues:[]});
  fireEvent.change(await screen.findByDisplayValue("học sinh"),{target:{value:"chuyên gia"}});
  fireEvent.change(screen.getByLabelText("Mục đích"),{target:{value:"summarize"}});
  fireEvent.change(screen.getByDisplayValue("Kick-off"),{target:{value:"Hiệp hai"}});
  const deferred = Promise.withResolvers<{job:{id:string}}>();
  api.analyse.mockImplementationOnce(() => deferred.promise);
  stageProposal();
  await waitFor(() => expect(api.analyse).toHaveBeenCalledWith(expect.objectContaining({
    prompt, overrides:{audience:"chuyên gia",goal:"summarize"}
  })));
  rerender(<GuidedPanel {...scope} locale="vi" prompt="Other" flush={async () => true} locked={false} onState={onState}/>);
  deferred.resolve({job:{id:"j1"}});
  await waitFor(() => expect(onState).toHaveBeenLastCalledWith({dirty:true,busy:false}));
  expect(screen.getByLabelText<HTMLInputElement>("Đối tượng").value).toBe("chuyên gia");
  expect(screen.getByLabelText<HTMLSelectElement>("Mục đích").value).toBe("summarize");
  expect(screen.getByDisplayValue("Hiệp hai")).toBeTruthy();
  expect(screen.queryByRole("button",{name:"Nhận đề xuất"})).toBeNull();
  expect(api.enqueueOutline).not.toHaveBeenCalled();
  expect(api.bind).not.toHaveBeenCalled();
});

it("retains unsaved text after a workspace conflict until reload is confirmed", async () => {
  const {onState} = open();
  fireEvent.change(await screen.findByDisplayValue("Kick-off"),{target:{value:"Half time"}});
  api.saveOutlineDraft.mockRejectedValueOnce(new APIError(409,"workspace_conflict","Changed"));
  fireEvent.click(screen.getByRole("button",{name:"Lưu bản nháp"}));
  const reload = await screen.findByRole("button",{name:"Tải bản đã lưu"});
  const confirm = vi.spyOn(window,"confirm").mockReturnValueOnce(false).mockReturnValueOnce(true);
  fireEvent.click(reload);
  expect(confirm).toHaveBeenCalledOnce();
  expect(screen.getByDisplayValue("Half time")).toBeTruthy();
  expect(onState).toHaveBeenLastCalledWith({dirty:true,busy:false});
  fireEvent.click(reload);
  expect(await screen.findByDisplayValue("Kick-off")).toBeTruthy();
  expect(onState).toHaveBeenLastCalledWith({dirty:false,busy:false});
});

it("retries the same draft write after a lost response without creating a second revision", async () => {
  const {onState} = open();
  fireEvent.change(await screen.findByDisplayValue("Kick-off"),{target:{value:"Half time"}});
  api.saveOutlineDraft.mockRejectedValueOnce(new APIError(0,"network","Disconnected"))
    .mockImplementationOnce(async ({content}) => ({
      workspace:{...workspace,version:3,outlineId:"saved"},outline:{...outline,...content,id:"saved"},issues:[]
    }));
  fireEvent.click(screen.getByRole("button",{name:"Lưu bản nháp"}));
  await screen.findByRole("button",{name:"Tải bản đã lưu"});
  fireEvent.click(screen.getByRole("button",{name:"Lưu bản nháp"}));
  await waitFor(() => expect(onState).toHaveBeenLastCalledWith({dirty:false,busy:false}));
  expect(api.saveOutlineDraft.mock.calls[1][0]).toEqual(api.saveOutlineDraft.mock.calls[0][0]);
});
