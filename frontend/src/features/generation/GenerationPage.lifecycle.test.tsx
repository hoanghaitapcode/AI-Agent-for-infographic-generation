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

const billing = { paymentEnvironment: "sandbox", topupsEnabled: true, spendingEnabled: true };
async function setup(handle: (request: Incoming) => Promise<Response>, paid = false, blank = false) {
  const calls: Incoming[] = [];
  let document = { ...fixture(), documentId: artifactId };
  if (blank) document.elements = [];
  let prompt = "";
  const request: typeof fetch = async (url, options) => {
    const req = { path: String(url), method: options?.method ?? "GET", body: typeof options?.body === "string" ? JSON.parse(options.body) : options?.body, signal: options?.signal };
    calls.push(req);
    if (req.path.endsWith("/capabilities")) return Response.json({ providerMode: "real", imageGeneration: { available: true, providerMode: "real" }, billing: paid ? billing : undefined });
    if (req.path.endsWith("/billing/account")) return Response.json({ ...billing, available: 1000, held: 0, minTopupVnd: 10000, maxTopupVnd: 5000000 });
    if (req.path.endsWith("/auth/me")) return Response.json({ user: { id: projectId, displayName: "Studio user", email: "studio@example.com" } });
    if (req.path.endsWith(`/projects/${projectId}`)) return Response.json({ project });
    if (req.path.endsWith("/document")) {
      if (req.method === "PUT") document = { ...(req.body as { spec: typeof document }).spec, revision: document.revision + 1 };
      return Response.json(document);
    }
    if (req.path.endsWith(`/artifacts/${artifactId}`)) {
      if (req.method === "PATCH") prompt = (req.body as { prompt: string }).prompt;
      return Response.json({ artifact: { id: artifactId, prompt } });
    }
    if (req.path.endsWith("/jobs/latest")) return Response.json({ job: null });
    return handle(req);
  };
  vi.stubGlobal("fetch", request);
  await act(async () => { render(<ToastProvider><GenerationPage projectId={projectId} artifactId={artifactId} embedded /></ToastProvider>); });
  return { calls };
}
const tick = async (ms: number) => { await act(async () => { await vi.advanceTimersByTimeAsync(ms); }); };
const promptInput = () => screen.getByLabelText(/Bạn muốn tạo hình ảnh gì|Chủ đề hoặc nội dung có sẵn/) as HTMLTextAreaElement;
beforeEach(() => { vi.useFakeTimers(); sessionStorage.clear(); });
afterEach(() => { cleanup(); vi.useRealTimers(); vi.unstubAllGlobals(); sessionIdentity.end(); });

it.each([false, true])("shows a binding quote before submitting, including a new frame (%s)", async blank => {
  const view = await setup(async req => {
    if (req.path.endsWith("/billing/quotes")) return Response.json({
      operation: "generate", projectId, units: 1, quoteToken: "signed", totalCredits: 500, expiresAt: new Date(Date.now() + 300000),
      lines: [{ index: 1, baseVnd: 450, editSurchargeVnd: 0, promptSurchargeVnd: 50, credits: 500 }],
    });
    if (req.path.endsWith("/images/generate")) return Response.json({ ...req.body as object, jobId, projectId, artifactId,
      status: "succeeded", resultAssetId: assetId, creditCharge: { state: "captured", reservedCredits: 500, chargedCredits: 470 } });
    return new Response("", { status: 404 });
  }, true, blank);
  fireEvent.change(promptInput(), { target: { value: "  Hà Nội mùa thu  " } });
  if (blank) {
    fireEvent.click(screen.getByRole("button", { name: /Chuẩn bị khung/ }));
    await tick(0);
  }
  await tick(800);
  const calls = (suffix: string) => view.calls.filter(req => req.path.endsWith(suffix));
  expect(calls("/images/generate")).toHaveLength(0);
  const quote = calls("/billing/quotes")[0].body as Record<string, unknown>;
  expect(quote).toMatchObject({ projectId, artifactId, operation: "generate", contentMode: "quick", prompt: "Hà Nội mùa thu" });
  fireEvent.click(screen.getByTestId("content-generate"));
  await tick(0);
  expect(calls("/images/generate")[0].body).toMatchObject({ quoteToken: "signed", prompt: quote.prompt, targetId: quote.targetId,
    baseRevision: quote.baseRevision, size: quote.size, quality: quote.quality, contentMode: "quick" });
  expect(JSON.stringify(sessionStorage)).not.toContain("signed");
  expect(screen.getByText(/470 credit/)).toBeTruthy();
});

it("guided: retries an unavailable draft store without losing the brief or invoking AI", async () => {
  let reads = 0;
  const view = await setup(async req => {
    if (!req.path.endsWith("/content")) throw Error("unexpected request");
    if (++reads === 1) return Response.json({error: {code: "content_unavailable", message: "PRIVATE ERROR"}}, {status: 503});
    return Response.json({version: 0, draft: {}});
  });
  fireEvent.change(promptInput(), { target: { value: "Mô tả về Real Madrid" } });
  fireEvent.click(screen.getByRole("button", { name: "Duyệt nội dung trước" }));
  await tick(0);
  expect(screen.getByText(/Kho bản nháp/).getAttribute("role")).toBe("alert");
  expect(screen.queryByText(/PRIVATE ERROR/)).toBeNull();
  expect(screen.queryByRole("button", {name:"Tạo bản nháp với AI"})).toBeNull();
  fireEvent.change(screen.getByLabelText(/Đối tượng hướng tới/), {target: {value: "Công chúng"}});
  fireEvent.click(screen.getByRole("button", {name:"Thử tải lại"}));
  expect(screen.getByRole("status", {name: "Đang tải bản nháp"})).toBeTruthy();
  await tick(0);
  expect(screen.queryByText(/Kho bản nháp/)).toBeNull();
  expect(promptInput().value).toBe("Mô tả về Real Madrid");
  expect(screen.getByDisplayValue("Công chúng")).toBeTruthy();
  const create = screen.getByRole("button", {name: "Tạo bản nháp với AI"});
  expect(screen.getByLabelText(/Mức chi tiết cho AI/).compareDocumentPosition(create) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  expect(screen.getByRole("button", {name: "Dùng nội dung này"})).toBeTruthy();
  expect(view.calls.filter(req => req.path.includes("/content")).map(req => req.method)).toEqual(["GET", "GET"]);
});

it("studio: a hung content analysis releases controls at 45s and preserves the idea", async () => {
  const view = await setup(async req => req.path.endsWith("/content")
    ? Response.json({ version: 0, draft: {} }) : new Promise(() => {}));
  fireEvent.change(promptInput(), { target: { value: "Keep my coastal town" } });
  fireEvent.click(screen.getByRole("button", { name: /Duyệt nội dung trước/ }));
  await tick(0);
  fireEvent.click(screen.getByRole("button", { name: /Tạo bản nháp/ }));
  await tick(44999);
  expect(promptInput().disabled).toBe(true);
  await tick(1);
  expect(promptInput().disabled).toBe(false);
  expect(promptInput().value).toBe("Keep my coastal town");
  expect(view.calls.filter(req => req.path.endsWith("/content/analyze"))).toHaveLength(1);
});

it("studio: uncertain enqueue times out at 15s and retries the identical request without another document write", async () => {
  const view = await setup(() => new Promise(() => {}));
  fireEvent.change(promptInput(), { target: { value: "A coastal illustration" } });
  fireEvent.click(screen.getByRole("button", { name: "Tạo hình minh họa" }));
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
  fireEvent.click(screen.getByRole("button", { name: "Tạo hình minh họa" }));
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
  fireEvent.click(screen.getByRole("button", { name: "Tạo hình minh họa" }));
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
  fireEvent.click(screen.getByRole("button", { name: "Tạo hình minh họa" }));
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
  fireEvent.click(screen.getByRole("button", { name: "Tạo hình minh họa" }));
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
  fireEvent.click(screen.getByRole("button", { name: "Tạo hình minh họa" }));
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
  expect(screen.getByRole<HTMLButtonElement>("button", { name: "Tạo lại hình ảnh" }).disabled).toBe(false);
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
  fireEvent.click(screen.getByRole("button", { name: "Tạo hình minh họa" }));
  await tick(0);
  await tick(3000);
  expect(notifications.getByRole("alert").textContent).toContain("Chưa phân tích được nội dung");
  await tick(delay);
  fireEvent.click(screen.getByRole("button", { name: "Tạo lại hình ảnh" }));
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
  fireEvent.click(screen.getByRole("button", { name: "Tạo hình minh họa" }));
  await tick(0);
  expect(screen.getByText(/Hãy mô tả rõ chủ đề/, { selector: '[role="alert"]' })).toBeTruthy();
  expect(screen.queryByText(/PRIVATE REJECTION/)).toBeNull();
  expect(screen.queryByRole("button", { name: "Thử lại yêu cầu cũ" })).toBeNull();
  expect(promptInput().value).toBe("...");
  expect(promptInput().disabled).toBe(false);
  fireEvent.change(promptInput(), { target: { value: "Quy trình tái chế giấy" } });
  fireEvent.click(screen.getByRole("button", { name: "Tạo hình minh họa" }));
  await tick(0);
  const submissions = view.calls.filter(req => req.path.endsWith("/images/generate"));
  expect(submissions).toHaveLength(2);
  expect(submissions[1].body).toMatchObject({ prompt: "Quy trình tái chế giấy" });
});

it.each(["analyze", "import"] as const)("guided: %s, preview and submit the approved version once", async (action) => {
  const input = {prompt:"Bốn mùa", language:"vi", sourceOnly:false, source:"", detail:"standard"};
  const draft = {title:"Bốn mùa", subtitle:"", sections:[{heading:"Mùa xuân",kind:"list",visual:"",items:[{label:"Hoa",description:"",origin:"ai",quote:""}]}], missing:[]};
  const view = await setup(async req => {
    if (req.path.endsWith("/content")) return Response.json({version:0,draft:{}});
    if (req.path.endsWith("/content/"+action)) return Response.json({version:1,input,draft,approved:false,quantityWarnings:[{path:"sections[0].items[0].description",value:"70%"}]});
    if (req.path.endsWith("/content/plans")) return Response.json({plans:[],profile:{structure:"overview"},selected:{blocks:[],reading:{level:"balanced"}}});
    if (req.path.endsWith("/content/approve")) return Response.json({version:2,input,draft,approved:true});
    return new Promise(()=>{});
  });
  fireEvent.change(promptInput(),{target:{value:input.prompt}});
  fireEvent.click(screen.getByRole("button",{name:/Duyệt nội dung trước/}));
  await tick(0);
  const brief = { audience: "Học sinh lớp 5", goal: "Phân biệt bốn mùa qua cây cối" };
  fireEvent.change(screen.getByLabelText(/Đối tượng hướng tới/), {target:{value:brief.audience}});
  fireEvent.change(screen.getByLabelText(/Mục tiêu truyền tải/), {target:{value:brief.goal}});
  fireEvent.click(screen.getByRole("button",{name:action === "import" ? /Dùng nội dung này/ : /Tạo bản nháp/}));
  await tick(0);
  await tick(300);
  const count=(suffix:string)=>view.calls.filter(req=>req.path.endsWith(suffix));
  expect(screen.getByTestId("quantity-warning").textContent).toContain("70%");
  expect(count("/content/" + action)[0].body).toMatchObject({input:brief});
  expect(count("/content/plans")).toHaveLength(1);
  expect(count("/content/approve")).toHaveLength(0);
  fireEvent.click(screen.getByTestId("content-generate"));
  await tick(10);
  expect(count("/content/analyze")).toHaveLength(action==="analyze" ? 1 : 0);
  expect(count("/content/import")).toHaveLength(action==="import" ? 1 : 0);
  expect(count("/content/approve")).toHaveLength(1);
  expect(count("/images/generate")[0]?.body).toMatchObject({contentMode:"guided",contentVersion:2});
});
