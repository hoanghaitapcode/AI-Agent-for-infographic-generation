import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { renderWithI18n as render } from "@/i18n/testing";
import { GuidedPanel } from "./GuidedPanel";

const api = vi.hoisted(() => ({
  workspace: vi.fn(), source: vi.fn(), brief: vi.fn(), analysis: vi.fn(), outline: vi.fn(),
  saveOutlineDraft: vi.fn(), analyse: vi.fn(), bind: vi.fn(), enqueueOutline: vi.fn(),
  job: vi.fn(), jobs: vi.fn().mockResolvedValue({items:[]}),
}));
vi.mock("./api", () => ({planningApi: () => api}));
vi.mock("@/features/auth/api", () => ({getMe: async () => ({id:"owner"})}));

afterEach(() => {
  cleanup();
  sessionStorage.clear();
  vi.clearAllMocks();
});

const scope = {projectId:"p", artifactId:"a"};
const refs = {sourceId:"s", analysisId:"analysis", briefId:"b", directionId:null, directionSetId:null};
const workspace = {...scope, ...refs, version:2, outlineId:"original", approvedOutlineId:null};
const brief = {audience:"Fans", goal:"guide", contentLanguage:"en", mustKeepNotes:[], desiredPageCount:"auto", detail:"standard"};
const analysis = {...scope, ...refs, id:"analysis", topic:"Sport", mainMessage:"Game", contentInput:{prompt:"Game",sourceId:null,overrides:{}},
  units:[], evaluation:{brief, decision:"enrich", reason:"More details", origins:{topic:"prompt",mainMessage:"inferred",goal:"inferred",audience:"inferred",contentLanguage:"inferred"}}};
const line = {id:"line",text:"Kick-off",origin:"source",unitIds:[],preservedFactIds:[]};
const outline = {...scope,...refs,id:"original",status:"draft",brief,schemaVersion:"structured-v2",pagePlan:{budget:650,pageCount:1,reason:"One page"},
  pages:[{id:"p1", title:"Sport", sections:[{...line,id:"s1",text:"",heading:"",textLabels:[line]}]}]};

function open() {
  api.workspace.mockResolvedValue({workspace,articlePlanning:{enabled:true,schemaVersion:1}});
  api.source.mockResolvedValue({source:{...scope,id:"s",text:"Game"}});
  api.brief.mockResolvedValue({brief:{...brief,...scope,id:"b"}});
  api.analysis.mockResolvedValue({analysis});
  api.outline.mockResolvedValue({outline,issues:[]});
  const onState = vi.fn();
  const view = render(<GuidedPanel {...scope} locale="vi" prompt="Game" flush={async () => true} locked={false} onState={onState}/>);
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
    content:expect.objectContaining({brief:{...brief,goal:"summarize"}})
  }));
  expect(screen.getByDisplayValue("Half time")).toBeTruthy();
  expect(api.analyse).not.toHaveBeenCalled();
});
