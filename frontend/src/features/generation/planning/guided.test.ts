import { act, renderHook, waitFor, cleanup } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { usePlanning } from "./usePlanning";

afterEach(() => { cleanup(); vi.unstubAllGlobals(); sessionStorage.clear(); });

const scope = { projectId:"p", artifactId:"a" };
const input = {prompt:"Football", locale:"en", outputLanguage:"en", sourceOnly:false, overrides:{}} as const;

function fixture(decision: string, textProviderMode = "mock") {
  const writes: string[] = [];
  const refs = {sourceId:"source", briefId:"brief", analysisId:"analysis"};
  const workspace = {...scope, version:0, sourceId:null, briefId:null, analysisId:null,
    directionSetId:null, directionId:null, outlineId:null, approvedOutlineId:null};
  const job = (kind:string) => ({...scope, id:kind, kind, baseWorkspaceVersion:kind === "analysis" ? 0 : 1,
    status:"succeeded", inputRefs:refs, result:{resourceType:kind, id:kind}});
  vi.stubGlobal("fetch", async (path:string, options:RequestInit) => {
    const endpoint = path.split("/").pop()!;
    if (options.method !== "GET") writes.push(endpoint);
    switch (endpoint) {
      case "me": return Response.json({user:{id:"owner", displayName:"Me", email:"test@example.org"}});
      case "workspace": return Response.json({workspace:options.method === "PUT" ? {...workspace,...refs,version:1} : workspace,
        articlePlanning:{enabled:true, schemaVersion:1,textProviderMode}});
      case "content-analysis-jobs": return Response.json({job:job("analysis")});
      case "outline-jobs": return Response.json({job:job("outline")});
      case "outline-drafts": return Response.json({workspace:{...workspace,...refs,version:2,outlineId:"saved"},outline:{
        ...scope,...refs,id:"saved",status:"draft",schemaVersion:"structured-v2",pagePlan:{budget:650},pages:[{title:"Sports"}]}});
      case "sources": return Response.json({source:{...scope,id:"extra"}});
      case "preview": return Response.json({content:{pages:[{title:"Preview"}]},suggestions:[{id:"extra",text:"New fact",unitIds:["u"]}],issues:[]});
      case "source": return Response.json({source:{...scope,id:"source", text:input.prompt}});
      case "brief": return Response.json({brief:{...scope,id:"brief",mustKeepNotes:[]}});
      case "analysis": case "outline":
        if (path.includes("/jobs/")) return Response.json({job:job(endpoint)});
        return Response.json({[endpoint]:{...scope,...refs,id:endpoint,contentInput:{...input,sourceId:null},
          evaluation:{decision,reason:"Which team?"}, status:"draft",schemaVersion:"structured-v2",pagePlan:{budget:650},brief:{goal:"guide"},pages:[{title:"Sports"}]}});
      default: throw Error(path);
    }
  });
  return writes;
}

it("clarifies without replacing the workspace or starting an outline", async () => {
  const writes = fixture("clarify");
  const {result} = renderHook(() => usePlanning("p","a"));
  await waitFor(() => expect(result.current.loaded?.enabled).toBe(true));
  await act(() => result.current.analyse(input, ""));
  expect(result.current.question).toBe("Which team?");
  expect(writes).toEqual(["content-analysis-jobs"]);
});

it("follows a single analysis through activation and content-first outline without approval", async () => {
  const writes = fixture("enrich");
  const {result} = renderHook(() => usePlanning("p","a"));
  await waitFor(() => expect(result.current.loaded?.enabled).toBe(true));
  await act(() => result.current.analyse(input, ""));
  expect(writes).toEqual(["content-analysis-jobs", "workspace", "outline-jobs"]);
  expect(result.current.outlineDraft?.pages[0].title).toBe("Sports");
});

it("retains the server page plan and brief for a structured draft", async () => {
  fixture("proceed");
  const {result} = renderHook(() => usePlanning("p","a"));
  await waitFor(() => expect(result.current.loaded?.enabled).toBe(true));
  await act(() => result.current.analyse(input, ""));
  expect(result.current.outlineDraft).toMatchObject({schemaVersion:"structured-v2",pagePlan:{budget:650},brief:{goal:"guide"}});
});

it("previews supplements only against the saved draft without changing it", async () => {
  const writes = fixture("proceed");
  const {result} = renderHook(() => usePlanning("p","a"));
  await waitFor(() => expect(result.current.loaded?.enabled).toBe(true));
  await act(() => result.current.analyse(input, ""));
  await act(async () => { expect(await result.current.preview(2, "New fact")).toBeUndefined(); });
  await act(async () => { expect(await result.current.saveOutlineDraft()).toBe(true); });
  await act(async () => {
    const preview = await result.current.preview(2, "New fact");
    expect(preview?.suggestions[0].text).toBe("New fact");
  });
  expect(result.current.outlineDraft?.pages[0].title).toBe("Sports");
  expect(writes.slice(-2)).toEqual(["sources", "preview"]);
});

it("keeps workspace access separate from permission to submit analysis", async () => {
  const writes = fixture("proceed", "none");
  const {result} = renderHook(() => usePlanning("p","a"));
  await waitFor(() => expect(result.current.loaded?.enabled).toBe(true));
  await act(() => result.current.analyse(input, ""));
  expect(writes).toEqual([]);
});

it("reports unconfirmed when outline polling expires and resumes the same job", async () => {
  const writes = fixture("proceed");
  const { result } = renderHook(() => usePlanning("p", "a"));
  await waitFor(() => expect(result.current.loaded?.enabled).toBe(true));
  const respond = fetch;
  vi.useFakeTimers();
  try {
    vi.stubGlobal("fetch", async (path: string, options: RequestInit) => {
      const response = await respond(path, options);
      if (!path.endsWith("/jobs/outline")) return response;
      const { job } = await response.json();
      vi.setSystemTime(Date.now() + 180_000);
      return Response.json({ job: { ...job, status: "running", result: null } });
    });
    await act(async () => {
      const pending = result.current.analyse(input, "");
      await vi.advanceTimersByTimeAsync(1500);
      await pending;
    });
    expect(result.current.outlineInterrupted).toBe(true);
    expect(result.current.error).toBe("unconfirmed");
    vi.stubGlobal("fetch", respond);
    await act(() => result.current.startOutlineJob());
    expect(result.current.outlineDraft?.pages[0].title).toBe("Sports");
    expect(writes.filter(path => path === "outline-jobs")).toHaveLength(1);
  } finally {
    vi.useRealTimers();
  }
});

it("keeps the saved draft and its binding when replacement fails", async () => {
  const writes = fixture("enrich");
  const { result } = renderHook(() => usePlanning("p", "a"));
  await waitFor(() => expect(result.current.loaded?.enabled).toBe(true));
  await act(() => result.current.analyse(input, ""));
  await act(async () => { await result.current.saveOutlineDraft(); });
  const respond = fetch;
  vi.stubGlobal("fetch", async (path: string, options: RequestInit) => {
    const response = await respond(path, options);
    if (!path.includes("/jobs/")) return response;
    const { job } = await response.json();
    return Response.json({ job: { ...job, baseWorkspaceVersion: 2,
      ...(job.kind === "outline" ? {status:"failed", result:null, error:{code:"failed"}} : {}) } });
  });
  writes.length = 0;
  await act(() => result.current.analyse(input, ""));
  expect(writes).toEqual(["content-analysis-jobs", "outline-jobs"]);
  expect(result.current.error).toBe("failed");
  expect(result.current.loaded?.workspace.outlineId).toBe("saved");
  expect(result.current.outlineDraft?.pages[0].title).toBe("Sports");
});

it("reuses explicit brief options and output language on reanalysis", async () => {
  fixture("proceed");
  const overrides = {goal:"guide", audience:"Experts", mustKeepNotes:["football"], desiredPageCount:2};
  const respond = fetch;
  const submissions: unknown[] = [];
  vi.stubGlobal("fetch", async (path: string, options: RequestInit) => {
    if (path.endsWith("/content-analysis-jobs")) submissions.push(JSON.parse(String(options.body)));
    const response = await respond(path, options);
    if (!path.endsWith("/analyses/analysis")) return response;
    const {analysis} = await response.json();
    return Response.json({analysis:{...analysis,contentInput:{...analysis.contentInput,outputLanguage:"vi",overrides}}});
  });
  const { result } = renderHook(() => usePlanning("p", "a"));
  await waitFor(() => expect(result.current.loaded?.enabled).toBe(true));
  await act(() => result.current.analyse(input, ""));
  await act(() => result.current.analyse({prompt:"New prompt", locale:"en", sourceOnly:false}, ""));
  expect(submissions[1]).toMatchObject({outputLanguage:"vi",overrides});
});
