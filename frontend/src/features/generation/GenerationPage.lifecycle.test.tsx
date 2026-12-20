import { act, cleanup, fireEvent, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { renderWithI18n as render } from "@/i18n/testing";
import { GenerationPage } from "./GenerationPage";
import { ToastProvider } from "@/components/ui/toast";
import { fixture } from "@/features/editor/tests/fixture";
import { sessionIdentity } from "@/features/auth/session-identity";
import { logout } from "@/features/auth/api";

const router = { push: vi.fn(), replace: vi.fn() };
vi.mock("next/navigation", () => ({ useRouter: () => router }));
const projectId = "11111111-1111-4111-8111-111111111111";
const artifactId = "44444444-4444-4444-8444-444444444444";
const jobId = "22222222-2222-4222-8222-222222222222";
const assetId = "33333333-3333-4333-8333-333333333333";
const project = { id: projectId, name: "Studio", createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-01T00:00:00Z" };
type Incoming = { path: string; method: string; body: unknown; signal?: AbortSignal | null };

async function setup(handle: (request: Incoming) => Promise<Response>, afterPatch?: (prompt: string) => Promise<void>, catalog = {}) {
  const calls: Incoming[] = [];
  let document = { ...fixture(), documentId: artifactId };
  let prompt = "";
  const request: typeof fetch = async (url, options) => {
    const req = { path: String(url), method: options?.method ?? "GET", body: typeof options?.body === "string" ? JSON.parse(options.body) : options?.body, signal: options?.signal };
    calls.push(req);
    if (req.path.endsWith("/capabilities")) return Response.json({ providerMode: "real", imageGeneration: { available: true, providerMode: "real", ...catalog } });
    if (req.path.endsWith("/auth/me")) return Response.json({ user: { id: projectId, displayName: "Studio user", email: "studio@example.com" } });
    if (req.path.endsWith(`/projects/${projectId}`)) return Response.json({ project });
    if (req.path.endsWith("/document")) {
      if (req.method === "PUT") document = { ...(req.body as { spec: typeof document }).spec, revision: document.revision + 1 };
      return Response.json(document);
    }
    if (req.path.endsWith(`/artifacts/${artifactId}`)) {
      if (req.method === "PATCH") {
        prompt = (req.body as { prompt: string }).prompt;
        await afterPatch?.(prompt);
      }
      return Response.json({ artifact: { id: artifactId, projectId, prompt, ...(req.method === "PATCH" && req.body as object) } });
    }
    if (req.path.endsWith("/jobs/latest")) return Response.json({ job: null });
    return handle(req);
  };
  vi.stubGlobal("fetch", request);
  await act(async () => { render(<ToastProvider><GenerationPage projectId={projectId} artifactId={artifactId} embedded /></ToastProvider>); });
  return { calls };
}
const tick = async (ms: number) => { await act(async () => { await vi.advanceTimersByTimeAsync(ms); }); };
const promptInput = () => screen.getByLabelText("Bạn muốn tạo hình ảnh gì?") as HTMLTextAreaElement;
beforeEach(() => { vi.useFakeTimers(); sessionStorage.clear(); });
afterEach(() => { cleanup(); vi.useRealTimers(); vi.unstubAllGlobals(); sessionIdentity.end(); });

it.each([true, false])("studio: Quick preserves a legacy Guided draft (Planning=%s)", async enabled => {
  const scope = {projectId, artifactId};
  const refs = {sourceId:"s", briefId:"b", analysisId:"analysis"};
  const text = "Giữ chai thủy tinh khô";
  const section = {id:"one",heading:"Bước một",text,unitIds:["unit"],preservedFactIds:[],origin:"source"};
  const reads: Record<string,unknown> = {
    workspace: {workspace:{...scope,...refs,version:3,outlineId:"draft",approvedOutlineId:null},
      articlePlanning:{enabled,schemaVersion:1,textProviderMode:enabled ? "mock" : "none"}},
    jobs: {items:[]},
    "sources/s": {source:{...scope,id:"s",text}},
    "briefs/b": {brief:{...scope,id:"b",goal:"guide",audience:"Fans",detail:"standard",
      contentLanguage:"vi",desiredPageCount:1,mustKeepNotes:[]}},
    "analyses/analysis": {analysis:{...scope,...refs,id:"analysis",topic:"Tái chế",mainMessage:"Tái chế tại nhà",
      units:[{id:"unit",text,priority:"required",facts:[],evidence:[]}],ambiguities:[],unmetMustKeepNotes:[]}},
    "outlines/draft": {outline:{...scope,...refs,id:"draft",status:"draft",contentHash:"original",
      pages:[{id:"p1",title:"Tái chế",sections:[section]}],requiredUnitIds:["unit"],omittedUnits:[],repetitions:[],acknowledgments:[]},issues:[]},
  };
  const {calls} = await setup(async req => {
    const key = req.path.split("/planning/")[1]?.split("?")[0];
    if (req.method === "GET" && key && key in reads) return Response.json(reads[key]);
    if (req.path.endsWith("/content-analysis-jobs")) return Response.json({
      error:{code:"text_provider_unavailable",message:"offline"}},{status:503});
    if (req.path.endsWith("/images/generate")) return Response.json({...req.body as object,...scope,jobId,status:"queued"});
    return new Response(null,{status:404});
  });
  const clickButton = async (name:string) => {
    fireEvent.click(screen.getByRole("button",{name}));
    await tick(0);
  };
  const prompt = "Bóng đá";
  fireEvent.change(promptInput(), {target:{value:prompt}});
  await clickButton("Duyệt nội dung trước");
  const title = screen.getByDisplayValue("Tái chế");
  if (enabled) {
    fireEvent.change(title,{target:{value:"Tiêu đề chưa lưu"}});
    await clickButton("Phân tích lại");
    expect(screen.getByText(/Dịch vụ phân tích đang tạm ngừng/)).toBeTruthy();
    expect(screen.getByLabelText<HTMLTextAreaElement>(/Bài viết nguồn/).value).toBe(text);
    expect(promptInput().value).toBe(prompt);
  } else {
    expect(screen.getByText(/Tính năng phân tích hiện chưa mở/)).toBeTruthy();
  }
  expect(calls.some(req => req.path.endsWith("/images/generate"))).toBe(false);
  await clickButton("Tạo nhanh");
  await clickButton("Tạo 1 ảnh");
  await clickButton("Duyệt nội dung trước");
  expect(screen.getByDisplayValue(enabled ? "Tiêu đề chưa lưu" : "Tái chế")).toBeTruthy();
  expect(calls.filter(req => req.method === "POST").map(req => req.path.split("/").at(-1)))
    .toEqual(enabled ? ["content-analysis-jobs","generate"] : ["generate"]);
  expect(calls.find(req => req.path.endsWith("/images/generate"))?.body).toMatchObject({prompt});
});

it.each(["late", "timeout", "invalid", "reopen"])("studio: Quick freezes manual layout and style despite Suggest (%s)", async scenario => {
  const pending = Promise.withResolvers<Response>();
  const prompt = "Bóng đá";
  const catalog = {
    layouts:[{id:"bento-grid",vi:"Lưới thẻ",en:"Bento grid",instruction:"Cards"},
      {id:"hub-spoke",vi:"Sơ đồ trung tâm",en:"Hub and spoke",instruction:"Spokes"}],
    styles:["chalkboard","origami","bold-graphic","technical-schematic"].map((id,i) => ({
      id,vi:id,en:id,group:i+1,recommendedLayout:id === "technical-schematic" ? "hub-spoke" : "bento-grid"
    })),
  };
  const review = () => Response.json({analysisId:assetId,recommendations:catalog.styles.slice(0,3).map(style => ({
    layoutId:"bento-grid",styleId:style.id,reason:"Đề xuất "+style.id
  }))});
  const {calls} = await setup(async req => {
    if (req.path.endsWith("/suggest-designs")) {
      if (scenario === "invalid") return Response.json({recommendations:[]});
      if (scenario === "reopen") return review();
      // Only the late-response case simulates a transport that ignores cancellation.
      if (scenario === "timeout") req.signal?.addEventListener("abort", () => {
        pending.reject(new DOMException("Aborted", "AbortError"));
      }, {once:true});
      return pending.promise;
    }
    return new Promise<Response>(() => {});
  }, undefined, catalog);
  fireEvent.change(promptInput(),{target:{value:prompt}});
  const click = (name:string) => fireEvent.click(screen.getByRole("button",{name}));
  click("Gợi ý thiết kế");
  await tick(0);
  if (scenario === "timeout") {
    await tick(29999);
    expect(screen.getByText("Đang phân tích nội dung…")).toBeTruthy();
    await tick(1);
    expect(calls.find(req => req.path.endsWith("/suggest-designs"))?.signal?.reason).toBe("timeout");
    expect(screen.queryByText("Đang phân tích nội dung…")).toBeNull();
  }
  if (scenario === "reopen") {
    click("Ẩn gợi ý");
    click("Gợi ý thiết kế");
    expect(screen.getByText("Đề xuất chalkboard")).toBeTruthy();
  }
  fireEvent.change(screen.getByLabelText("Bố cục infographic"),{target:{value:"hub-spoke"}});
  click("technical-schematic");
  click("Tạo 1 ảnh");
  await tick(0);
  const posts = () => calls.filter(req => req.method === "POST");
  expect(posts().map(req => req.path.split("/").at(-1))).toEqual(["suggest-designs","generate"]);
  expect(posts()[0].body).toEqual({prompt,locale:"vi"});
  const frozen = posts()[1].body;
  expect(frozen).toMatchObject({prompt,layoutId:"hub-spoke",styleId:"technical-schematic",idempotencyKey:expect.any(String)});
  expect(frozen).not.toHaveProperty("analysisId");
  expect(frozen).not.toHaveProperty("reason");
  if (scenario === "late") await act(async () => pending.resolve(review()));
  await tick(15000);
  click("Thử lại yêu cầu cũ");
  await tick(0);
  expect(posts()).toHaveLength(3);
  expect(posts()[2].body).toEqual(frozen);
});

it.each([true, false])("studio: generates the visible prompt after Enhance (undo=%s)", async undo => {
  const originalPrompt = "Bóng đá";
  const enhancedPrompt = "Bóng đá trên sân cỏ";
  const view = await setup(async req => {
    if (req.path.endsWith("/images/enhance-prompt")) return Response.json({ originalPrompt, enhancedPrompt });
    if (req.path.endsWith("/images/generate")) return new Promise<Response>(() => {});
    return new Response(null, { status: 404 });
  });
  fireEvent.change(promptInput(), { target: { value: originalPrompt } });
  fireEvent.click(screen.getByRole("button", { name: /Tinh chỉnh bằng AI/ }));
  await tick(0);
  expect(promptInput().value).toBe(enhancedPrompt);
  if (undo) fireEvent.click(screen.getByRole("button", { name: "Hoàn tác tinh chỉnh" }));
  const prompt = undo ? originalPrompt : enhancedPrompt;
  expect(promptInput().value).toBe(prompt);
  fireEvent.click(screen.getByRole("button", { name: "Tạo 1 ảnh" }));
  await tick(0);
  const posts = view.calls.filter(req => req.method === "POST");
  expect(posts.map(req => req.path.split("/").at(-1))).toEqual(["enhance-prompt", "generate"]);
  expect(posts[1].body).toMatchObject({ prompt });
});

it("studio: retries an undo before Generate if the previous PATCH committed but lost its ACK", async () => {
  const events: string[] = [];
  let loseAck!: () => void;
  const view = await setup(async req => {
    if (req.path.endsWith("/images/generate")) events.push("Generate");
    return new Promise<Response>(() => {});
  }, async prompt => {
    events.push("PATCH " + prompt);
    if (prompt === "B") await new Promise<void>((_, reject) => {
      loseAck = () => reject(new TypeError("offline"));
    });
    events.push("ACK " + prompt);
  });
  const edit = (value: string) => fireEvent.change(promptInput(), { target: { value } });
  const generate = () => fireEvent.click(screen.getByRole("button", { name: "Tạo 1 ảnh" }));
  edit("A");
  await tick(2000);
  edit("B");
  await tick(2000);
  edit("A");
  fireEvent.blur(promptInput());
  generate();
  await act(async () => loseAck());
  expect(events).toEqual(["PATCH A", "ACK A", "PATCH B"]);
  expect(promptInput().disabled).toBe(false);
  expect(promptInput().value).toBe("A");
  generate();
  await tick(0);
  expect(events).toEqual(["PATCH A", "ACK A", "PATCH B", "PATCH A", "ACK A", "Generate"]);
  expect(view.calls.find(req => req.path.endsWith("/images/generate"))?.body).toMatchObject({ prompt: "A" });
});

it("studio: a hung prompt enhancement releases controls at 15s and preserves the idea", async () => {
  await setup(() => new Promise(() => {}));
  fireEvent.change(promptInput(), { target: { value: "Keep my coastal town" } });
  fireEvent.click(screen.getByRole("button", { name: /Tinh chỉnh bằng AI/ }));
  await tick(14999);
  expect(promptInput().disabled).toBe(true);
  await tick(1);
  expect(promptInput().disabled).toBe(false);
  expect(promptInput().value).toBe("Keep my coastal town");
});

it("studio: uncertain enqueue times out at 15s and retries the identical request without another document write", async () => {
  const view = await setup(() => new Promise(() => {}));
  fireEvent.change(promptInput(), { target: { value: "A coastal illustration" } });
  fireEvent.click(screen.getByRole("button", { name: "Tạo 1 ảnh" }));
  await tick(0);
  await tick(15000);
  const retry = screen.getByRole("button", { name: "Thử lại yêu cầu cũ" }) as HTMLButtonElement;
  expect(retry.disabled).toBe(false);
  fireEvent.click(retry);
  await tick(0);
  const posts = view.calls.filter(req => req.path.endsWith("/images/generate"));
  expect(posts).toHaveLength(2);
  expect(posts[1].body).toEqual(posts[0].body);
  expect(view.calls.filter(req => req.path.endsWith("/document") && req.method === "PUT")).toHaveLength(0);
});

it("studio: a hung status read stops at 10s and recovery only reads the known job", async () => {
  let reads = 0;
  let accepted: Record<string, unknown> = {};
  const view = await setup(async req => {
    if (req.path.endsWith("/images/generate")) { accepted = { ...req.body as object, projectId, artifactId, jobId, status: "queued" }; return Response.json(accepted); }
    if (req.path.endsWith(`/jobs/${jobId}`)) {
      if (++reads === 1) return new Promise(() => {});
      return Response.json({ ...accepted, status: "succeeded", resultAssetId: assetId });
    }
    return new Response("", { status: 404 });
  });
  fireEvent.change(promptInput(), { target: { value: "A coastal illustration" } });
  fireEvent.click(screen.getByRole("button", { name: "Tạo 1 ảnh" }));
  await tick(0);
  await tick(10000);
  fireEvent.click(screen.getByRole("button", { name: "Kiểm tra trạng thái" }));
  await tick(0);
  expect(reads).toBe(2);
  expect(view.calls.filter(req => req.path.endsWith("/images/generate"))).toHaveLength(1);
  expect(screen.getByRole("button", { name: "Áp dụng vào tài liệu" })).toBeTruthy();
});

it("studio: logout fences a late job response while retaining the entered prompt", async () => {
  let release!: (response: Response) => void;
  const held = new Promise<Response>(resolve => { release = resolve; });
  let accepted: Record<string, unknown> = {};
  await setup(async req => {
    if (req.path.endsWith("/auth/logout")) return Response.json({ message: "Logged out" });
    if (req.path.endsWith("/images/generate")) { accepted = { ...req.body as object, projectId, artifactId, jobId, status: "queued" }; return Response.json(accepted); }
    if (req.path.endsWith(`/jobs/${jobId}`)) return held;
    return new Response("", { status: 404 });
  });
  fireEvent.change(promptInput(), { target: { value: "Keep this idea" } });
  fireEvent.click(screen.getByRole("button", { name: "Tạo 1 ảnh" }));
  await tick(0);
  await act(async () => { await logout(); release(Response.json({ ...accepted, status: "succeeded", resultAssetId: assetId })); });
  expect(screen.queryByRole("button", { name: "Áp dụng vào tài liệu" })).toBeNull();
  expect(promptInput().value).toBe("Keep this idea");
});

it.each([
  ["mock", "provider-job-1", true],
  ["real", "mock-looking-id", false],
  [undefined, "mock-looking-id", false],
] as const)("studio: provider mode %s is not inferred from providerJobId %s", async (providerMode, providerJobId, expectedMock) => {
  let accepted: Record<string, unknown> = {};
  await setup(async req => {
    if (req.path.endsWith("/images/generate")) { accepted = { ...req.body as object, projectId, artifactId, jobId, status: "queued", providerJobId }; return Response.json(accepted); }
    if (req.path.endsWith(`/jobs/${jobId}`)) return Response.json({ ...accepted, providerMode, status: "succeeded", resultAssetId: assetId });
    return new Response("", { status: 404 });
  });
  fireEvent.change(promptInput(), { target: { value: "Coastal town" } });
  fireEvent.click(screen.getByRole("button", { name: "Tạo 1 ảnh" }));
  await tick(0);
  expect(Boolean(screen.queryByText("Đây là ảnh mẫu từ dịch vụ mô phỏng, không phải kết quả từ AI thật."))).toBe(expectedMock);
});

it.each(["artifactId", "idempotencyKey"] as const)("studio: status with a mismatched %s cannot become an applicable result", async field => {
  let accepted: Record<string, unknown> = {};
  await setup(async req => {
    if (req.path.endsWith("/images/generate")) { accepted = { ...req.body as object, projectId, artifactId, jobId, status: "queued" }; return Response.json(accepted); }
    if (req.path.endsWith(`/jobs/${jobId}`)) return Response.json({ ...accepted, [field]: "99999999-9999-4999-8999-999999999999", status: "succeeded", resultAssetId: assetId });
    return new Response("", { status: 404 });
  });
  fireEvent.change(promptInput(), { target: { value: "Only this artifact" } });
  fireEvent.click(screen.getByRole("button", { name: "Tạo 1 ảnh" }));
  await tick(0);
  expect(screen.queryByRole("button", { name: "Áp dụng vào tài liệu" })).toBeNull();
  expect(screen.getByRole("button", { name: "Kiểm tra trạng thái" })).toBeTruthy();
});

it.each([
  ["design_analysis_unavailable", "Chưa phân tích được nội dung"],
  ["design_content_invalid", "Không thể xác minh nội dung đã phân tích"],
  ["design_prompt_too_long", "Nội dung thiết kế vượt giới hạn của nhà cung cấp"],
])("studio: %s preserves the prompt and never retries automatically", async (errorCode, title) => {
  let accepted: Record<string, unknown> = {};
  const view = await setup(async req => {
    if (req.path.endsWith("/images/generate")) {
      accepted = { ...req.body as object, projectId, artifactId, jobId, status: "queued" };
      return Response.json(accepted);
    }
    if (req.path.endsWith(`/jobs/${jobId}`)) {
      return Response.json({ ...accepted, status: "failed", errorCode, error: "PRIVATE ANALYZER MESSAGE" });
    }
    return new Response(null, { status: 404 });
  });
  const prompt = "Quy trình tái chế nhựa";
  fireEvent.change(promptInput(), { target: { value: prompt } });
  fireEvent.click(screen.getByRole("button", { name: "Tạo 1 ảnh" }));
  await tick(0);
  await tick(5000);
  expect(screen.getAllByText(title)).toHaveLength(2);
  const toast = within(screen.getByRole("region", { name: "Thông báo kết quả thao tác" })).getByRole("alert");
  expect(toast.textContent).toContain(title);
  expect(toast.textContent).toContain("Chưa gửi yêu cầu tạo ảnh");
  expect(screen.queryByText("Chưa tạo được hình minh họa.")).toBeNull();
  expect(screen.queryByText(/PRIVATE ANALYZER/)).toBeNull();
  expect(promptInput().value).toBe(prompt);
  expect(promptInput().disabled).toBe(false);
  expect(screen.getByRole<HTMLButtonElement>("button", { name: "Tạo lại 1 ảnh" }).disabled).toBe(false);
  expect(view.calls.filter(req => req.path.endsWith("/images/generate"))).toHaveLength(1);
});

it.each([0, 9000])("studio: retry after %d ms does not replay the previous analysis failure", async delay => {
  const nextId = "66666666-6666-4666-8666-666666666666";
  let accepted: Record<string, unknown> = {};
  let submissions = 0;
  await setup(async req => {
    if (req.path.endsWith("/images/generate")) {
      const id = ++submissions === 1 ? jobId : nextId;
      accepted = { ...req.body as object, projectId, artifactId, jobId: id, status: "queued" };
      return Response.json(accepted);
    }
    if (req.path.endsWith(`/jobs/${jobId}`)) {
      return Response.json({ ...accepted, status: "failed", errorCode: "design_analysis_unavailable" });
    }
    if (req.path.endsWith(`/jobs/${nextId}`)) return Response.json({ ...accepted, status: "running" });
    return new Response(null, { status: 404 });
  });
  const notifications = within(screen.getByRole("region", { name: "Thông báo kết quả thao tác" }));
  fireEvent.change(promptInput(), { target: { value: "Câu lạc bộ Barcelona" } });
  fireEvent.click(screen.getByRole("button", { name: "Tạo 1 ảnh" }));
  await tick(0);
  await tick(3000);
  expect(notifications.getByRole("alert").textContent).toContain("Chưa phân tích được nội dung");
  await tick(delay);
  fireEvent.click(screen.getByRole("button", { name: "Tạo lại 1 ảnh" }));
  await tick(0);
  expect(submissions).toBe(2);
  expect(notifications.queryByRole("alert")).toBeNull();
  expect(screen.queryByText("Chưa phân tích được nội dung")).toBeNull();
});

it("studio: a rejected prompt stays editable instead of entering uncertain replay", async () => {
  const view = await setup(async req => req.path.endsWith("/images/generate")
    ? Response.json({ error: { code: "design_content_invalid", message: "PRIVATE REJECTION" } }, { status: 400 })
    : new Response(null, { status: 404 }));
  fireEvent.change(promptInput(), { target: { value: "..." } });
  fireEvent.click(screen.getByRole("button", { name: "Tạo 1 ảnh" }));
  await tick(0);
  expect(screen.getByText(/Hãy mô tả rõ chủ đề/, { selector: '[role="alert"]' })).toBeTruthy();
  expect(screen.queryByText(/PRIVATE REJECTION/)).toBeNull();
  expect(screen.queryByRole("button", { name: "Thử lại yêu cầu cũ" })).toBeNull();
  expect(promptInput().value).toBe("...");
  expect(promptInput().disabled).toBe(false);
  fireEvent.change(promptInput(), { target: { value: "Quy trình tái chế giấy" } });
  fireEvent.click(screen.getByRole("button", { name: "Tạo 1 ảnh" }));
  await tick(0);
  const submissions = view.calls.filter(req => req.path.endsWith("/images/generate"));
  expect(submissions).toHaveLength(2);
  expect(submissions[1].body).toMatchObject({ prompt: "Quy trình tái chế giấy" });
});
