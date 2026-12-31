import { act, cleanup, fireEvent, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { renderWithI18n as render } from "@/i18n/testing";
import { ProjectWorkspace } from "@/features/artifacts/ProjectWorkspace";
import { SessionSync } from "@/features/auth/components/SessionSync";
import { sessionIdentity } from "@/features/auth/session-identity";
import { fixture } from "@/features/editor/tests/fixture";
import type { CapabilitiesResponse, EditImageRequest, ImageEditJob, ImageVersion } from "@/features/images/api";
import { GenerationPage } from "./GenerationPage";

const router = { push: vi.fn(), replace: vi.fn() };
vi.mock("next/navigation", () => ({ useRouter: () => router }));

const projectId = "11111111-1111-4111-8111-111111111111";
const artifactId = "22222222-2222-4222-8222-222222222222";
const jobId = "33333333-3333-4333-8333-333333333333";
const uploadedId = "44444444-4444-4444-8444-444444444444";
const project = { id: projectId, name: "Studio", createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-01T00:00:00Z" };
const path = `/api/v1/projects/${projectId}/artifacts/${artifactId}`;
const version = (versionNumber: number, parentVersionId: string | null = null): ImageVersion => ({
  versionId: `version-${versionNumber}`, versionNumber, parentVersionId,
  operation: parentVersionId ? "edit" : "generate", assetId: `image-${versionNumber}`,
  assetUrl: `/api/v1/assets/image-${versionNumber}`, createdAt: "2026-01-01T00:00:00Z",
});

type Incoming = { path: string; method: string; body: unknown };

function stubWorkspace(handle: (request: Incoming) => Response | Promise<Response>, capabilities?: () => CapabilitiesResponse | Response) {
  const calls: Incoming[] = [];
  vi.stubGlobal("fetch", async (url: RequestInfo | URL, options?: RequestInit) => {
    const request = { path: String(url), method: options?.method ?? "GET", body: typeof options?.body === "string" ? JSON.parse(options.body) : options?.body };
    calls.push(request);
    if (request.path.endsWith("/auth/me")) return Response.json({ user: { id: projectId, displayName: "Studio user", email: "studio@example.com" } });
    if (request.path.endsWith(`/projects/${projectId}`)) return Response.json({ project });
    if (request.path === `${path}/document` && request.method === "GET") return Response.json({ ...fixture(), documentId: artifactId, elements: [] });
    if (request.path === path) return Response.json({ artifact: { id: artifactId, prompt: "" } });
    if (request.path === `${path}/jobs/latest`) return Response.json({ job: null });
    if (request.path === "/api/v1/capabilities") {
      const response = capabilities?.() ?? { imageEdit: { available: true, defaults: { size: "1024x1024", quality: "low" } }, providerMode: "real", imageGeneration: { available: true, providerMode: "real" } };
      return response instanceof Response ? response : Response.json(response);
    }
    if (!capabilities && request.path === "/api/v1/images/pricing") return Response.json({
      defaultSize: "1024x1024", defaultQuality: "low", validUntil: new Date(Date.now() + 60000),
      editSurchargeVnd: 60, tiers: [{ size: "1024x1024", quality: "low", priceVnd: 50 }],
    });
    if (request.path.startsWith("/api/v1/assets/") && request.method === "GET") return new Response(new Blob(["test"], { type: "image/png" }));
    return handle(request);
  });
  return calls;
}

const tick = async (ms = 0) => { await act(async () => { await vi.advanceTimersByTimeAsync(ms); }); };
const mount = async (onNavigationStateChange?: React.ComponentProps<typeof GenerationPage>["onNavigationStateChange"]) => {
  const page = render(<GenerationPage projectId={projectId} artifactId={artifactId} embedded onNavigationStateChange={onNavigationStateChange} />);
  await tick();
  return page;
};
const inputPrompt = (value: string) => fireEvent.change(screen.getByLabelText("Bạn muốn thay đổi điều gì?"), { target: { value } });
const submit = () => fireEvent.click(screen.getByRole("button", { name: "Chỉnh ảnh" }));

beforeEach(() => {
  vi.clearAllMocks();
  vi.useFakeTimers();
  sessionStorage.clear();
  vi.stubGlobal("URL", class extends URL {
    static createObjectURL() { return "blob:mock-image"; }
    static revokeObjectURL() { /* no real URL was created */ }
  });
});
afterEach(() => { cleanup(); vi.useRealTimers(); vi.unstubAllGlobals(); sessionIdentity.end(); });

it("uploads a new reference first, then quotes the saved asset before a paid edit", async () => {
  const billing = { paymentEnvironment: "sandbox" as const, topupsEnabled: true, spendingEnabled: true };
  const calls = stubWorkspace(request => {
    if (request.path.endsWith("/billing/account")) return Response.json({ ...billing, available: 5000, held: 0, minTopupVnd: 10000, maxTopupVnd: 5000000 });
    if (request.path.endsWith("/assets/upload")) return Response.json({ projectId, assetId: artifactId });
    if (request.path.endsWith("/billing/quotes")) return Response.json({
      operation: "edit", projectId, units: 1, quoteToken: "edit-signed", totalCredits: 450, expiresAt: new Date(Date.now()+2000),
      lines: [{ index: 1, baseVnd: 400, editSurchargeVnd: 50, promptSurchargeVnd: 0, credits: 450 }],
    });
    if (request.path.endsWith("/images/edit")) return Response.json({ ...request.body as object, jobId, projectId, artifactId, kind: "edit_image", status: "queued" });
    if (request.path.endsWith("kind=edit_image")) return Response.json({ job: null });
    return new Response("", { status: 404 });
  }, () => ({ providerMode: "real", imageGeneration: { available: true, providerMode: "real" }, billing }));
  await mount();
  fireEvent.change(screen.getByLabelText("Tải ảnh nguồn"), { target: { files: [new File(["test"], "draft.png", { type: "image/png" })] } });
  inputPrompt("Đổi màu");
  fireEvent.click(screen.getByRole("button", { name: /Tải ảnh lên và xem giá/ }));
  await tick();
  await tick(700);
  expect(calls.find(c => c.path.endsWith("/billing/quotes"))?.body).toEqual({ operation: "edit", projectId, artifactId, sourceAssetId: artifactId, prompt: "Đổi màu" });
  expect(calls.some(c => c.path.endsWith("/images/edit"))).toBe(false);
  await tick(2000);
  fireEvent.click(screen.getByRole("button", { name: "Cập nhật báo giá" }));
  await tick(700);
  fireEvent.click(screen.getByRole("button", { name: /Chỉnh ảnh.*450/ }));
  await tick();
  expect(calls.find(c => c.path.endsWith("/images/edit"))?.body).toMatchObject({ sourceAssetId: artifactId, quoteToken: "edit-signed" });
  expect(calls.filter(c => c.path.endsWith("/assets/upload"))).toHaveLength(1);
  expect(JSON.stringify(sessionStorage)).not.toContain("edit-signed");
});

it("uses the selected GPTi2 tier for generation and the server default plus one reference for Edit", async () => {
  let refresh = false;
  const calls = stubWorkspace(request => {
    if (request.path === "/api/v1/images/pricing") {
      if (refresh) return new Response("", { status: 503 });
      return Response.json({
        model: "gpt-image-2", defaultSize: "1536x1536", defaultQuality: "medium",
        validUntil: new Date(Date.now() + 5000).toISOString(), editSurchargeVnd: 63,
        tiers: [
          { size: "1024x1024", quality: "low", priceVnd: 57 },
          { size: "1024x1024", quality: "medium", priceVnd: 351 },
          { size: "768x1024", quality: "medium", priceVnd: 237 },
          { size: "1536x1536", quality: "medium", priceVnd: 481 },
        ],
      });
    }
    if (request.path === "/api/v1/me/image-credentials") return Response.json({ credentials: [] });
    if (request.path.startsWith(`${path}/image-versions?`)) return Response.json({ items: [version(1)], nextBefore: null });
    if (request.path === `${path}/jobs/latest?kind=edit_image`) return Response.json({ job: null });
    return new Response("", { status: 404 });
  }, () => ({
    providerMode: "real", imageGeneration: { available: true, providerMode: "real", byokProviders: ["gpti2"] },
    imageEdit: { available: true, byokProviders: ["gpti2"] },
  }));
  await mount();
  expect(screen.getByText("57 đ")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: /Cân bằng/ }));
  expect(screen.getByText("351 đ")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Sinh nền và chèn chữ" }));
  expect(screen.getByRole("option", { name: "Cân bằng · 237 đ" })).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Sinh nguyên tấm" }));
  fireEvent.click(screen.getByRole("button", { name: "Chỉnh từ ảnh này" }));
  expect(screen.getByText(/Ước tính 544 đ/)).toBeTruthy();
  fireEvent.change(screen.getByRole("combobox", { name: "Nguồn phí" }), { target: { value: "gpti2" } });
  expect(screen.queryByText("351 đ")).toBeNull();
  expect(screen.getByText(/Ước tính 544 đ/)).toBeTruthy();
  fireEvent.change(screen.getByRole("combobox", { name: "Nguồn thanh toán chỉnh ảnh" }), { target: { value: "gpti2" } });
  expect(screen.queryByText(/Ước tính 544 đ/)).toBeNull();
  fireEvent.change(screen.getByRole("combobox", { name: "Nguồn phí" }), { target: { value: "platform" } });
  refresh = true;
  await tick(5000);
  expect(calls.filter(request => request.path === "/api/v1/images/pricing")).toHaveLength(2);
  expect(screen.queryByText("351 đ")).toBeNull();
  expect(screen.queryByText("340 đ")).toBeNull();
});

it("does not request GPTi2 prices in mock mode", async () => {
  const calls = stubWorkspace(() => new Response("", { status: 404 }), () => ({
    providerMode: "mock", imageGeneration: { available: true, providerMode: "mock" },
  }));
  await mount();
  expect(calls.some(request => request.path === "/api/v1/images/pricing")).toBe(false);
  expect(screen.queryByText("Chi phí ước tính:")).toBeNull();
});

it("preserves the Edit draft across a cross-tab recheck of the same account", async () => {
  const calls = stubWorkspace(request => {
    if (request.path.startsWith(`${path}/image-versions?`)) return Response.json({ items: [version(1)], nextBefore: null });
    if (request.path === `${path}/jobs/latest?kind=edit_image`) return Response.json({ job: null });
    return new Response("", { status: 404 });
  });
  render(<><SessionSync /><GenerationPage projectId={projectId} artifactId={artifactId} embedded /></>);
  await tick();
  fireEvent.click(screen.getByRole("button", { name: "Chỉnh từ ảnh này" }));
  inputPrompt("Đổi nền nhưng giữ bản nháp");
  const draft = screen.getByLabelText("Bạn muốn thay đổi điều gì?");

  act(() => window.dispatchEvent(new StorageEvent("storage", { key: "infocraft:session-change", newValue: "login:recheck" })));
  expect(screen.queryByRole("button", { name: "Chỉnh ảnh" })).toBeNull();
  await tick();

  expect(screen.getByLabelText("Bạn muốn thay đổi điều gì?")).toBe(draft);
  expect(draft).toHaveProperty("value", "Đổi nền nhưng giữ bản nháp");
  expect(screen.getByRole("button", { name: "Chỉnh ảnh" })).toHaveProperty("disabled", false);
  expect(calls.some(call => call.method !== "GET")).toBe(false);
});

it("asks before leaving an Edit draft and preserves the source and prompt when staying", async () => {
  stubWorkspace(request => {
    if (request.path === `/api/v1/projects/${projectId}/artifacts`) {
      return Response.json({ items: [{ id: artifactId, projectId, name: "Matcha", revision: 1, prompt: "" }] });
    }
    if (request.path.endsWith("/planning/workspace")) {
      return Response.json({ workspace: { projectId, artifactId, version: 0 }, articlePlanning: { enabled: false } });
    }
    if (request.path.startsWith(`${path}/image-versions?`)) return Response.json({ items: [version(1)], nextBefore: null });
    if (request.path === `${path}/jobs/latest?kind=edit_image`) return Response.json({ job: null });
    return new Response("", { status: 404 });
  });
  render(<ProjectWorkspace projectId={projectId} artifactId={artifactId} />);
  await tick();
  fireEvent.click(screen.getByRole("button", { name: "Chỉnh từ ảnh này" }));
  inputPrompt("Đổi nền sang xanh");

  const selectLayers = () => fireEvent.click(screen.getByRole("button", { name: "Lớp chữ" }));
  const dialog = () => within(screen.getByRole("dialog", { name: "Bỏ thay đổi chưa lưu?" }));
  selectLayers();
  fireEvent.click(dialog().getByRole("button", { name: "Ở lại" }));
  await tick();
  expect(router.push).not.toHaveBeenCalled();
  expect(screen.getByRole("button", { name: "Chỉnh ảnh" })).toHaveProperty("disabled", false);
  expect(screen.getByLabelText("Bạn muốn thay đổi điều gì?")).toHaveProperty("value", "Đổi nền sang xanh");

  selectLayers();
  fireEvent.click(dialog().getByRole("button", { name: "Bỏ thay đổi và tiếp tục" }));
  await tick();
  expect(router.push).toHaveBeenCalledWith(`/projects/${projectId}/artifacts/${artifactId}?mode=layers`);
});

it("protects a local upload and keeps a rejected Edit draft until an attempt is accepted", async () => {
  const navigation = vi.fn();
  let finishUpload!: (response: Response) => void;
  const upload = new Promise<Response>(resolve => { finishUpload = resolve; });
  let uploads = 0;
  let rejectEdit = true;
  const calls = stubWorkspace(request => {
    if (request.path.startsWith(`${path}/image-versions?`)) return Response.json({ items: [], nextBefore: null });
    if (request.path === `${path}/jobs/latest?kind=edit_image`) return Response.json({ job: null });
    if (request.path === "/api/v1/assets/upload") {
      return ++uploads === 1 ? upload : Response.json({ projectId, assetId: uploadedId });
    }
    if (request.path === `${path}/images/edit`) {
      return rejectEdit ? Response.json({ error: { code: "invalid_request" } }, { status: 400 }) :
        Response.json({ ...request.body as EditImageRequest, kind: "edit_image", jobId, projectId, artifactId, status: "queued" });
    }
    return new Response("", { status: 404 });
  }, () => ({
    providerMode: "real", imageGeneration: {
      available: true, providerMode: "real",
      layouts: [{
        id: "linear-progression", vi: "Tuần tự", en: "Linear progression", instruction: "Show steps.",
        variants: [{ id: "process", vi: "Quy trình", en: "Process", instruction: "Number the steps." }],
      }],
    },
  }));
  await mount(navigation);
  fireEvent.change(screen.getByLabelText("Tải ảnh nguồn"), { target: { files: [new File(["test"], "draft.png", { type: "image/png" })] } });
  const form = within(screen.getByRole("button", { name: "Chỉnh ảnh" }).closest("form")!);
  fireEvent.change(form.getByLabelText("Bố cục infographic"), { target: { value: "linear-progression" } });
  fireEvent.change(form.getByLabelText("Biến thể bố cục"), { target: { value: "process" } });
  inputPrompt("Giữ bản nháp này");
  submit();
  expect(navigation).toHaveBeenLastCalledWith({ dirty: true, busy: true });

  finishUpload(Response.json({ projectId, assetId: uploadedId }));
  await tick();
  expect(navigation).toHaveBeenLastCalledWith({ dirty: true, busy: false });
  expect(screen.getByLabelText("Bạn muốn thay đổi điều gì?")).toHaveProperty("value", "Giữ bản nháp này");

  rejectEdit = false;
  submit();
  await tick();
  expect(navigation).toHaveBeenLastCalledWith({ dirty: false, busy: false });
  const edits = calls.filter(request => request.path === `${path}/images/edit`);
  expect(edits).toHaveLength(2);
  for (const request of edits) {
    expect(request.body).toMatchObject({ layoutId: "linear-progression", variantId: "process" });
  }
});

it("edits a selected version, respects the version viewed during processing, and can edit the new result", async () => {
  const first = version(1);
  const second = version(2);
  const third = version(3, first.versionId);
  let latest: ImageEditJob | null = null;
  let complete = false;
  const calls = stubWorkspace(request => {
    if (request.path.startsWith(`${path}/image-versions?`)) return Response.json({ items: complete ? [third, second, first] : [second, first], nextBefore: null });
    if (request.path === `${path}/jobs/latest?kind=edit_image`) return Response.json({ job: latest });
    if (request.path === `${path}/images/edit`) {
      const input = request.body as EditImageRequest;
      latest = { ...input, kind: "edit_image", jobId, projectId, artifactId, status: "queued" };
      return Response.json(latest, { status: 202 });
    }
    if (request.path === `/api/v1/jobs/${jobId}`) return Response.json(complete ? { ...latest, status: "succeeded", resultAssetId: third.assetId, versionId: third.versionId } : latest);
    return new Response("", { status: 404 });
  });
  await mount();
  fireEvent.click(screen.getByRole("button", { name: "Phiên bản 1" }));
  fireEvent.click(screen.getByRole("button", { name: "Chỉnh từ ảnh này" }));
  expect(screen.getByText(/Ước tính 110 đ/)).toBeTruthy();
  inputPrompt("Đổi nền sang xanh");
  submit();
  submit();
  await tick();

  const posts = () => calls.filter(call => call.path === `${path}/images/edit`);
  expect(posts()).toHaveLength(1);
  expect(posts()[0].body).toEqual({ prompt: "Đổi nền sang xanh", idempotencyKey: expect.any(String), sourceVersionId: first.versionId });
  fireEvent.click(screen.getByRole("button", { name: "Phiên bản 2" }));
  complete = true;
  await tick(1500);
  expect(screen.getByRole("button", { name: "Phiên bản 2" }).getAttribute("aria-pressed")).toBe("true");
  expect(screen.getByRole("button", { name: "Phiên bản 3" })).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Xem ảnh đã chỉnh" }));
  expect(screen.getByRole("button", { name: "Phiên bản 3" }).getAttribute("aria-pressed")).toBe("true");
  expect(screen.queryByRole("button", { name: "Áp dụng vào tài liệu" })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Chỉnh từ ảnh này" }));
  inputPrompt("Làm ảnh sáng hơn");
  submit();
  await tick();
  expect(posts()).toHaveLength(2);
  expect(posts()[1].body).toEqual({ prompt: "Làm ảnh sáng hơn", idempotencyKey: expect.any(String), sourceVersionId: third.versionId });
  expect(calls.some(call => call.path === `${path}/document` && call.method !== "GET")).toBe(false);
});

it("reuses the same uploaded source and key after a timeout and resumes an accepted edit with GET after reload", async () => {
  let posts = 0;
  let latest: ImageEditJob | null = null;
  const calls = stubWorkspace(request => {
    if (request.path.startsWith(`${path}/image-versions?`)) return Response.json({ items: [], nextBefore: null });
    if (request.path === `${path}/jobs/latest?kind=edit_image`) return Response.json({ job: latest });
    if (request.path === "/api/v1/assets/upload") return Response.json({ projectId, assetId: uploadedId });
    if (request.path === `${path}/images/edit`) {
      if (++posts === 1) return new Promise<Response>(() => {});
      const input = request.body as EditImageRequest;
      latest = { ...input, kind: "edit_image", jobId, projectId, artifactId, status: "queued" };
      return Response.json(latest, { status: 202 });
    }
    if (request.path === `/api/v1/jobs/${jobId}`) return Response.json(latest);
    return new Response("", { status: 404 });
  });
  const navigation = vi.fn();
  const mounted = await mount(navigation);
  fireEvent.change(screen.getByLabelText("Tải ảnh nguồn"), { target: { files: [new File(["test"], "source.png", { type: "image/png" })] } });
  inputPrompt("Đổi nền sang xanh");
  submit();
  await tick(15000);
  expect(posts).toBe(1);
  expect(navigation).toHaveBeenLastCalledWith({ dirty: false, busy: false });
  mounted.unmount();
  const resumed = await mount();
  fireEvent.click(screen.getByRole("button", { name: "Thử lại yêu cầu chỉnh cũ" }));
  await tick();
  const requests = calls.filter(call => call.path === `${path}/images/edit`);
  expect(requests).toHaveLength(2);
  expect(requests[1].body).toEqual(requests[0].body);
  expect(requests[0].body).toEqual({ prompt: "Đổi nền sang xanh", idempotencyKey: expect.any(String), sourceAssetId: uploadedId });
  expect(calls.filter(call => call.path === "/api/v1/assets/upload")).toHaveLength(1);
  resumed.unmount();
  const reads = calls.filter(call => call.path === `/api/v1/jobs/${jobId}`).length;
  await mount();
  expect(posts).toBe(2);
  expect(calls.filter(call => call.path === `/api/v1/jobs/${jobId}`)).toHaveLength(reads + 1);
});

it("only checks the known job after an unknown provider outcome until a new charge is acknowledged", async () => {
  const source = version(1);
  const newJobId = "55555555-5555-4555-8555-555555555555";
  let latest: ImageEditJob | null = null;
  const requests: EditImageRequest[] = [];
  const calls = stubWorkspace(request => {
    if (request.path.startsWith(`${path}/image-versions?`)) return Response.json({ items: [source], nextBefore: null });
    if (request.path === `${path}/jobs/latest?kind=edit_image`) return Response.json({ job: latest });
    if (request.path === `${path}/images/edit` && request.method === "POST") {
      const input = request.body as EditImageRequest;
      requests.push(input);
      latest = { ...input, kind: "edit_image", jobId: requests.length === 1 ? jobId : newJobId, projectId, artifactId, status: "queued" };
      return Response.json(latest, { status: 202 });
    }
    if (request.path === `/api/v1/jobs/${jobId}`) {
      if (!latest) throw new Error("Expected the original request to have been accepted");
      latest = { ...latest, status: "failed", errorCode: "provider_outcome_unknown" };
      return Response.json(latest);
    }
    if (request.path === `/api/v1/jobs/${newJobId}`) return Response.json(latest);
    return new Response("", { status: 404 });
  });
  const mounted = await mount();
  fireEvent.click(screen.getByRole("button", { name: "Chỉnh từ ảnh này" }));
  inputPrompt("Đổi nền sang xanh");
  submit();
  await tick();
  expect(requests).toHaveLength(1);

  const newEditButton = () => screen.getByRole<HTMLButtonElement>("button", { name: "Bắt đầu lượt chỉnh mới" });
  expect(newEditButton().disabled).toBe(true);
  fireEvent.click(newEditButton());
  fireEvent.submit(newEditButton().closest("form")!);
  await tick();
  expect(requests).toHaveLength(1);

  const reads = calls.filter(call => call.path === `/api/v1/jobs/${jobId}` && call.method === "GET").length;
  fireEvent.click(screen.getByRole("button", { name: "Kiểm tra trạng thái chỉnh ảnh" }));
  await tick();
  expect(calls.filter(call => call.path === `/api/v1/jobs/${jobId}` && call.method === "GET")).toHaveLength(reads + 1);
  expect(requests).toHaveLength(1);
  expect(newEditButton().disabled).toBe(true);

  mounted.unmount();
  await mount();
  expect(newEditButton().disabled).toBe(true);
  expect(requests).toHaveLength(1);
  fireEvent.click(screen.getByRole("checkbox", { name: "Tôi hiểu lượt chỉnh mới có thể bị tính thêm phí." }));
  expect(newEditButton().disabled).toBe(false);
  fireEvent.click(newEditButton());
  await tick();
  expect(requests).toHaveLength(2);
  expect(requests[1]).toEqual({ ...requests[0], idempotencyKey: expect.any(String) });
  expect(requests[1].idempotencyKey).not.toBe(requests[0].idempotencyKey);
});

it.each([false, true])("freezes private Edit separately from Generate and replays after reload with admission off (layout: %s)", async withLayout => {
  const first = version(1);
  const credentialId = "55555555-5555-4555-8555-555555555555";
  let admit = true;
  let posts = 0;
  const calls = stubWorkspace(request => {
    if (request.path === "/api/v1/me/image-credentials") return Response.json({ credentials: [{
      id: credentialId, label: "OpenAI test", provider: "openai", status: "active",
    }] });
    if (request.path.startsWith(`${path}/image-versions?`)) return Response.json({ items: [first], nextBefore: null });
    if (request.path === `${path}/jobs/latest?kind=edit_image`) return Response.json({ job: null });
    if (request.path === `${path}/images/edit`) {
      if (++posts === 1) return new Promise<Response>(() => {});
      return Response.json({ ...(request.body as EditImageRequest), kind: "edit_image", jobId, projectId, artifactId,
        status: "succeeded", resultAssetId: "new-image", versionId: "new-version" }, { status: 202 });
    }
    return new Response("", { status: 404 });
  }, () => ({
    providerMode: "unavailable", imageGeneration: {
      providerMode: "unavailable", available: false, byokProviders: ["gemini"],
      layouts: withLayout && admit ? [{
        id: "linear-progression", vi: "Tuần tự", en: "Linear progression", instruction: "Show steps.",
        variants: [{ id: "process", vi: "Quy trình", en: "Process", instruction: "Number the steps." }],
      }] : [],
    },
    imageEdit: { available: false, byokProviders: admit ? ["openai"] : [] },
  }));
  const mounted = await mount();
  const editBilling = within(screen.getByRole("group", { name: "Nguồn thanh toán chỉnh ảnh" }));
  const editSource = () => editBilling.getByRole<HTMLSelectElement>("combobox", { name: "Nguồn thanh toán chỉnh ảnh" });
  const editSubmit = () => screen.getByRole<HTMLButtonElement>("button", { name: "Chỉnh ảnh" });
  expect(editBilling.getByRole<HTMLOptionElement>("option", { name: "Gemini API" }).disabled).toBe(true);
  expect(editBilling.getByRole<HTMLOptionElement>("option", { name: "GPTi2 mặc định của InfoCraft" }).disabled).toBe(true);
  fireEvent.click(screen.getByRole("button", { name: "Chỉnh từ ảnh này" }));
  const canvas = screen.getByRole("button", { name: "Ảnh gốc để khoanh vùng chỉnh sửa" });
  canvas.setPointerCapture = vi.fn();
  vi.spyOn(canvas, "getBoundingClientRect").mockReturnValue(new DOMRect(10, 20, 400, 200));
  fireEvent.pointerDown(canvas, { pointerId: 1, button: 0, clientX: 310, clientY: 170 });
  fireEvent.pointerMove(canvas, { pointerId: 1, clientX: 110, clientY: 70 });
  fireEvent.pointerUp(canvas, { pointerId: 1, clientX: 110, clientY: 70 });
  expect(screen.getByRole("button", { name: "Bỏ vùng chọn" })).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Tròn" }));
  fireEvent.pointerDown(canvas, { pointerId: 2, button: 0, clientX: 10, clientY: 20 });
  fireEvent.pointerUp(canvas, { pointerId: 2, clientX: 50, clientY: 60 });
  expect(screen.getByRole("button", { name: "Xóa vùng 2" })).toBeTruthy();
  inputPrompt("Đổi nền");
  if (withLayout) {
    const form = within(editSubmit().closest("form")!);
    fireEvent.change(form.getByLabelText("Bố cục infographic"), { target: { value: "linear-progression" } });
    fireEvent.change(form.getByLabelText("Biến thể bố cục"), { target: { value: "process" } });
  }
  expect(editSubmit().disabled).toBe(true);
  fireEvent.change(editSource(), { target: { value: "openai" } });
  expect(editSubmit().disabled).toBe(true);
  fireEvent.change(editBilling.getByRole("combobox", { name: "Khóa cá nhân" }), { target: { value: credentialId } });
  expect(screen.getByRole<HTMLSelectElement>("combobox", { name: "Nguồn phí" }).value).toBe("platform");
  submit();
  await tick(15000);
  expect(posts).toBe(1);
  mounted.unmount();
  admit = false;
  sessionIdentity.end(); // invalidate the capabilities cache; the same owner signs in again on mount
  await mount();
  fireEvent.click(screen.getByRole("button", { name: "Thử lại yêu cầu chỉnh cũ" }));
  await tick();
  const requests = calls.filter(call => call.path === `${path}/images/edit`);
  expect(requests).toHaveLength(2);
  expect(requests[0].body).toEqual({ sourceVersionId: first.versionId, prompt: "Đổi nền",
    region: { left: 2500, top: 2500, right: 7500, bottom: 7500, additional: [{ shape: "circle", left: 0, top: 0, right: 1000, bottom: 2000 }] }, idempotencyKey: expect.any(String),
    ...(withLayout ? { layoutId: "linear-progression", variantId: "process" } : {}),
    imageBilling: { source: "user", provider: "openai", credentialId } });
  expect(requests[1].body).toEqual(requests[0].body);
  expect(screen.getByRole("button", { name: "Xem ảnh đã chỉnh" })).toBeTruthy();
});

it("recovers platform editing after a failed capability request without refreshing Studio", async () => {
  const first = version(1);
  let recovered = false;
  const calls = stubWorkspace(request => {
    if (request.path.startsWith(`${path}/image-versions?`)) return Response.json({ items: [first], nextBefore: null });
    if (request.path === `${path}/jobs/latest?kind=edit_image`) return Response.json({ job: null });
    return new Response("", { status: 404 });
  }, () => recovered ? {
    providerMode: "real",
    imageGeneration: { providerMode: "real", available: true },
    imageEdit: { available: true },
  } : Response.json({ error: { code: "dependency_unavailable" } }, { status: 503 }));
  await mount();

  const reads = (endpoint: string) => calls.filter(call => call.path === endpoint).length;
  const capabilityReads = reads("/api/v1/capabilities");
  const documentReads = reads(`${path}/document`);
  const file = screen.getByLabelText<HTMLInputElement>("Tải ảnh nguồn");
  expect(file.disabled).toBe(true);
  expect(screen.getByText("Không thể kiểm tra chế độ sinh ảnh.")).toBeTruthy();

  recovered = true;
  fireEvent.click(screen.getByRole("button", { name: "Tải lại cấu hình ảnh" }));
  await tick();
  expect(reads("/api/v1/capabilities")).toBe(capabilityReads + 1);
  expect(reads(`${path}/document`)).toBe(documentReads);
  expect(screen.getByLabelText("Tải ảnh nguồn")).toBe(file);
  expect(file.disabled).toBe(false);
  expect(screen.queryByText("Không thể kiểm tra chế độ sinh ảnh.")).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Chỉnh từ ảnh này" }));
  inputPrompt("Đổi nền");
  expect(screen.getByRole<HTMLButtonElement>("button", { name: "Chỉnh ảnh" }).disabled).toBe(false);
});

it.each([[false, "Thêm khóa"], [true, "Quản lý khóa"]])(
  "returns focus to Edit's key management trigger (active key: %s)", async (hasKey, label) => {
    stubWorkspace(request => {
      if (request.path === "/api/v1/me/image-credentials") return Response.json({ credentials: hasKey ? [{
        id: "openai-fixture", label: "OpenAI test", provider: "openai", status: "active",
      }] : [] });
      if (request.path.startsWith(`${path}/image-versions?`)) return Response.json({ items: [], nextBefore: null });
      if (request.path === `${path}/jobs/latest?kind=edit_image`) return Response.json({ job: null });
      return new Response("", { status: 404 });
    }, () => ({
      providerMode: "unavailable", imageGeneration: { providerMode: "unavailable", available: false },
      imageEdit: { available: false, byokProviders: ["openai"] },
    }));
    await mount();
    expect(screen.queryByRole("combobox", { name: "Nguồn phí" })).toBeNull();
    const editBilling = within(screen.getByRole("group", { name: "Nguồn thanh toán chỉnh ảnh" }));
    fireEvent.change(editBilling.getByRole("combobox", { name: "Nguồn thanh toán chỉnh ảnh" }), { target: { value: "openai" } });
    const opener = editBilling.getByRole("button", { name: label });
    opener.focus();
    fireEvent.click(opener);
    const close = screen.getByRole("button", { name: "Đóng phần quản lý khóa" });
    expect(document.activeElement).not.toBe(opener);
    close.focus();
    fireEvent.click(close);
    expect(screen.queryByRole("button", { name: "Đóng phần quản lý khóa" })).toBeNull();
    expect(document.activeElement).toBe(opener);
  },
);

it("maps uploaded references to chosen areas and charges only for images", async () => {
  const first = version(1);
  const uploads: string[] = [];
  const calls = stubWorkspace(request => {
    if (request.path.startsWith(path + "/image-versions?")) return Response.json({ items: [first], nextBefore: null });
    if (request.path === path + "/jobs/latest?kind=edit_image") return Response.json({ job: null });
    if (request.path === "/api/v1/assets/upload") {
      const file = (request.body as FormData).get("file") as File;
      uploads.push(file.name);
      return Response.json({ assetId: "id-" + file.name, projectId });
    }
    if (request.path === path + "/images/edit") return Response.json({ ...request.body as EditImageRequest,
      kind: "edit_image", jobId, projectId, artifactId, status: "queued" });
    return new Response("", { status: 404 });
  });
  await mount();
  fireEvent.click(screen.getByRole("button", { name: "Chỉnh từ ảnh này" }));
  const files = ["red.png", "blue.png"].map(name => new File(["image"], name, { type: "image/png" }));
  expect(screen.getByText(/Ước tính 110 đ/)).toBeTruthy();
  for (const file of files) {
    fireEvent.change(screen.getByLabelText("Thêm ảnh tham chiếu"), { target: { files: [file] } });
    if (file === files[0]) expect(screen.getByText(/Ước tính 170 đ/)).toBeTruthy();
  }
  expect(screen.getByText(/Ước tính 230 đ/)).toBeTruthy();
  const save = () => screen.getByRole<HTMLButtonElement>("button", { name: "Chỉnh bằng ảnh tham chiếu" });
  expect(save().disabled).toBe(true);
  const canvas = screen.getByRole("button", { name: "Ảnh gốc để khoanh vùng chỉnh sửa" });
  canvas.setPointerCapture = vi.fn();
  vi.spyOn(canvas, "getBoundingClientRect").mockReturnValue(new DOMRect(0, 0, 400, 400));
  for (const x of [0, 100, 200, 300]) {
    fireEvent.pointerDown(canvas, { button: 0, pointerId: 1, clientX: x, clientY: 0 });
    fireEvent.pointerUp(canvas, { pointerId: 1, clientX: x + 100, clientY: 100 });
  }
  const red = screen.getByLabelText<HTMLSelectElement>("Vùng cho red.png");
  const blue = screen.getByLabelText<HTMLSelectElement>("Vùng cho blue.png");
  expect(red.options.length).toBe(5);
  expect(red.value).toBe("0");
  expect(save().disabled).toBe(true);
  fireEvent.change(red, { target: { value: "2" } });
  fireEvent.change(blue, { target: { value: "4" } });
  fireEvent.change(red, { target: { value: "4" } });
  expect(blue.value).toBe("2");
  fireEvent.click(screen.getByRole("button", { name: "Xóa vùng 2" }));
  expect(red.value).toBe("3");
  expect(blue.value).toBe("0");
  expect(save().disabled).toBe(true);
  fireEvent.change(blue, { target: { value: "1" } });
  expect(screen.getByText(/Ước tính 230 đ/)).toBeTruthy();
  expect(canvas.querySelectorAll("img")).toHaveLength(1);
  fireEvent.click(save());
  await tick();
  expect(uploads).toEqual(["red.png", "blue.png"]);
  expect(calls.find(c => c.path === path + "/images/edit")?.body).toMatchObject({
    sourceVersionId: first.versionId, region: { left: 0, additional: [{ left: 5000 }, { left: 7500 }],
      composition: { mode: "references", assetIds: ["id-red.png", "id-blue.png"], regionNumbers: [3, 1] } },
  });
});


it("quotes uploaded references and invalidates the token when the selected region changes", async () => {
  const first = version(1);
  const billing = { paymentEnvironment: "sandbox" as const, topupsEnabled: true, spendingEnabled: true };
  let quotes = 0;
  const calls = stubWorkspace(request => {
    if (request.path.startsWith(path + "/image-versions?")) return Response.json({ items: [first], nextBefore: null });
    if (request.path.endsWith("kind=edit_image")) return Response.json({ job: null });
    if (request.path.endsWith("/billing/account")) return Response.json({ ...billing, available: 5000, held: 0, minTopupVnd: 10000, maxTopupVnd: 5000000 });
    if (request.path.endsWith("/assets/upload")) return Response.json({ projectId, assetId: uploadedId });
    if (request.path.endsWith("/billing/quotes")) return Response.json({
      operation: "edit", projectId, units: 1, quoteToken: "region-" + ++quotes, totalCredits: 170, expiresAt: new Date(Date.now()+60000),
      lines: [{ index: 1, baseVnd: 50, editSurchargeVnd: 120, promptSurchargeVnd: 0, credits: 170 }],
    });
    if (request.path.endsWith("/images/edit")) return Response.json({ ...request.body as object, jobId, projectId, artifactId, kind: "edit_image", status: "queued" });
    return new Response("", { status: 404 });
  }, () => ({ providerMode: "real", imageGeneration: { available: true, providerMode: "real" }, billing }));
  await mount();
  fireEvent.click(screen.getByRole("button", { name: "Chỉnh từ ảnh này" }));
  const canvas = screen.getByRole("button", { name: "Ảnh gốc để khoanh vùng chỉnh sửa" });
  canvas.setPointerCapture = vi.fn();
  vi.spyOn(canvas, "getBoundingClientRect").mockReturnValue(new DOMRect(0, 0, 400, 400));
  function draw(x: number) {
    fireEvent.pointerDown(canvas, { button: 0, pointerId: 1, clientX: x, clientY: 0 });
    fireEvent.pointerUp(canvas, { pointerId: 1, clientX: x + 100, clientY: 100 });
  }
  draw(0);
  fireEvent.change(screen.getByLabelText("Thêm ảnh tham chiếu"), { target: { files: [new File(["img"], "ref.png", { type: "image/png" })] } });
  fireEvent.change(screen.getByLabelText("Vùng cho ref.png"), { target: { value: "1" } });
  fireEvent.click(screen.getByRole("button", { name: /Tải ảnh lên và xem giá/ }));
  await tick();
  await tick(700);
  expect(quotes).toBe(1);
  expect(calls.some(c => c.path.endsWith("/images/edit"))).toBe(false);
  draw(200);
  expect(screen.getByRole<HTMLButtonElement>("button", { name: /Chỉnh bằng ảnh tham chiếu/ }).disabled).toBe(true);
  await tick(700);
  fireEvent.click(screen.getByRole("button", { name: /Chỉnh bằng ảnh tham chiếu.*170/ }));
  await tick();
  const approved = calls.filter(c => c.path.endsWith("/billing/quotes")).at(-1)?.body as EditImageRequest;
  expect(approved.region).toMatchObject({ additional: [{ left: 5000 }], composition: { assetIds: [uploadedId], regionNumbers: [1] } });
  expect(calls.find(c => c.path.endsWith("/images/edit"))?.body).toMatchObject({ region: approved.region, quoteToken: "region-2" });
  expect(calls.filter(c => c.path.endsWith("/assets/upload"))).toHaveLength(1);
});
