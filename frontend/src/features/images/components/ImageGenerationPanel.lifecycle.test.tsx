import { act, cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { renderWithI18n as render } from "@/i18n/testing";
import { ImageGenerationPanel } from "./ImageGenerationPanel";
import { createImageAPI } from "../api";
import { createDocumentAPI } from "../../editor/api/documents";
import { DocumentPersistence } from "../../editor/persistence";
import type { DocumentSpec, ImageElement } from "../../editor/types";
import { sessionIdentity } from "@/features/auth/session-identity";

const projectId = "11111111-1111-4111-8111-111111111111";
const jobId = "22222222-2222-4222-8222-222222222222";
const assetId = "33333333-3333-4333-8333-333333333333";
const initial: DocumentSpec = { schemaVersion: 1, documentId: projectId, revision: 1,
  canvas: { width: 800, height: 600, backgroundColor: "#ffffff" }, theme: { fontFamily: "Inter", primaryColor: "#000000" },
  elements: [{ id: "image-1", kind: "image", assetId: null, fit: "cover", altText: "Header",
    frame: { x: 10, y: 60, width: 400, height: 300 }, locks: { position: false, size: false, content: false } }] };
const queued = { jobId, status: "queued", projectId, targetId: "image-1", baseRevision: 1 };
const ready = { ...queued, status: "succeeded", resultAssetId: assetId, assetUrl: `/api/v1/assets/${assetId}`, createdAt: "2026-10-22", updatedAt: "2026-10-22" };
type Incoming = { path: string; method: string; body: unknown; signal?: AbortSignal | null };

async function setup(handle: (req: Incoming) => Promise<Response>, write?: (req: Incoming) => Promise<Response>) {
  const calls: Incoming[] = [];
  let saved = structuredClone(initial);
  const request: typeof fetch = async (url, options) => {
    const incoming = { path: String(url), method: options?.method ?? "GET", body: typeof options?.body === "string" ? JSON.parse(options.body) : options?.body, signal: options?.signal };
    calls.push(incoming);
    if (incoming.path.endsWith("/document")) {
      if (incoming.method === "PUT" && write) return write(incoming);
      if (incoming.method === "PUT") saved = { ...(incoming.body as { spec: DocumentSpec }).spec, revision: saved.revision + 1 };
      return Response.json(saved);
    }
    return handle(incoming);
  };
  const persistence = new DocumentPersistence(projectId, createDocumentAPI(request));
  await persistence.load();
  const capabilityFetcher = async () => ({
    providerMode: "real" as const,
    imageGeneration: { available: true, providerMode: "real" as const },
  });
  const props = { userId: "user-a", artifactId: "artifact-a", sessionEpoch: sessionIdentity.getSnapshot().epoch, projectId, targetElement: initial.elements[0] as ImageElement, baseRevision: 1, persistence, api: createImageAPI(request), capabilityFetcher };
  return { ...render(<ImageGenerationPanel {...props} />), props, calls, persistence };
}
const tick = async (ms: number) => { await act(async () => { await vi.advanceTimersByTimeAsync(ms); }); };
const prompt = () => screen.getByRole("textbox") as HTMLTextAreaElement;
const generate = () => screen.getByRole("button", { name: /Sinh ảnh mới/ });
beforeEach(() => { vi.useFakeTimers(); });
afterEach(() => { cleanup(); vi.useRealTimers(); });

it("R09-T01: a hung enqueue releases pending at 15s without losing the prompt", async () => {
  await setup(() => new Promise(() => {}));
  fireEvent.change(prompt(), { target: { value: "A coastal city" } });
  fireEvent.click(generate());
  await tick(14999);
  expect((screen.getByRole("button", { name: /Đang gửi yêu cầu/ }) as HTMLButtonElement).disabled).toBe(true);
  await tick(1);
  expect((generate() as HTMLButtonElement).disabled).toBe(false);
  expect(prompt().value).toBe("A coastal city");
});

it.each(["A different idea", "", "   "])("R09-T03: retry keeps the frozen payload when current input is %j", async editedPrompt => {
  const view = await setup(() => new Promise(() => {}));
  fireEvent.change(prompt(), { target: { value: "A coastal city" } });
  fireEvent.click(generate());
  await tick(15000);
  fireEvent.change(prompt(), { target: { value: editedPrompt } });
  fireEvent.click(screen.getByRole("button", { name: /Thử lại.*cùng Key/ }));
  await tick(0);
  const posts = view.calls.filter(call => call.path.endsWith("/images/generate"));
  expect(posts).toHaveLength(2);
  expect(posts[1].body).toEqual(posts[0].body);
  expect(posts[0].body).toMatchObject({ prompt: "A coastal city", idempotencyKey: expect.stringMatching(/^[0-9a-f-]{36}$/i) });
});

it("R09-T02: two activations before rendering create only one submission", async () => {
  const view = await setup(() => new Promise(() => {}));
  fireEvent.change(prompt(), { target: { value: "City" } });
  const button = generate();
  act(() => { button.click(); button.click(); });
  expect(view.calls.filter(call => call.path.endsWith("/images/generate"))).toHaveLength(1);
});

it("R09-T04: a hung status read stops at 10s and manual recovery only reads the known job", async () => {
  let reads = 0;
  const view = await setup(async req => {
    if (req.path.endsWith("/images/generate")) return Response.json(queued);
    if (++reads === 1) return new Promise(() => {});
    return Response.json(ready);
  });
  fireEvent.change(prompt(), { target: { value: "City" } });
  fireEvent.click(generate());
  await tick(0);
  await tick(9999);
  expect(screen.queryByRole("button", { name: /Kiểm tra trạng thái/ })).toBeNull();
  await tick(1);
  fireEvent.click(screen.getByRole("button", { name: /Kiểm tra trạng thái/ }));
  await tick(0);
  expect(screen.getByRole("button", { name: /Gắn vào phần tử/ })).toBeTruthy();
  expect(view.calls.filter(call => call.path.endsWith("/images/generate"))).toHaveLength(1);
  expect(reads).toBe(2);
});

it("R09-T01: a hung enhancement releases pending at 15s and keeps the original input", async () => {
  await setup(() => new Promise(() => {}));
  fireEvent.change(prompt(), { target: { value: "City" } });
  fireEvent.click(screen.getByRole("button", { name: /Tối ưu với AI/ }));
  await tick(15000);
  expect(prompt().disabled).toBe(false);
  expect(prompt().value).toBe("City");
});

it("R09-T01: a hung upload releases its input at 30s and retains the selected filename", async () => {
  const view = await setup(() => new Promise(() => {}));
  const input = view.container.querySelector('input[type="file"]') as HTMLInputElement;
  fireEvent.change(input, { target: { files: [new File(["png"], "city.png", { type: "image/png" })] } });
  await tick(29999);
  expect(input.disabled).toBe(true);
  await tick(1);
  expect(input.disabled).toBe(false);
  expect(input.files?.[0].name).toBe("city.png");
});

it.each(["target", "artifact", "account", "unmount"])("R09-T05/T06: %s change aborts local tracking and ignores a late successful enqueue", async kind => {
  let resolve!: (response: Response) => void;
  const view = await setup(async req => req.path.endsWith("/images/generate") ? new Promise(done => { resolve = done; }) : Response.json(ready));
  fireEvent.change(prompt(), { target: { value: "City" } });
  fireEvent.click(generate());
  const request = view.calls.find(call => call.path.endsWith("/images/generate"))!;
  if (kind === "unmount") view.unmount();
  else view.rerender(<ImageGenerationPanel {...view.props}
    targetElement={kind === "target" ? { ...view.props.targetElement, id: "image-2" } : view.props.targetElement}
    artifactId={kind === "artifact" ? "artifact-b" : "artifact-a"}
    userId={kind === "account" ? "user-b" : "user-a"} sessionEpoch={view.props.sessionEpoch + (kind === "account" ? 1 : 0)} />);
  expect(request.signal?.aborted).toBe(true);
  await act(async () => { resolve(Response.json(queued)); });
  await tick(0);
  expect(screen.queryByRole("button", { name: /Gắn vào phần tử/ })).toBeNull();
  expect(view.calls.filter(call => call.path.includes("/jobs/"))).toHaveLength(0);
  expect(vi.getTimerCount()).toBe(0);
});

it.each([401, 503, 422])("R09-T08: enhancement HTTP %s preserves input and never renders the upstream body", async status => {
  await setup(async () => Response.json({ error: { code: "request_failed", message: "SECRET upstream stack" } }, { status }));
  fireEvent.change(prompt(), { target: { value: "City" } });
  fireEvent.click(screen.getByRole("button", { name: /Tối ưu với AI/ }));
  await tick(0);
  expect(prompt().value).toBe("City");
  expect(prompt().disabled).toBe(false);
  expect(screen.queryByText(/SECRET upstream/)).toBeNull();
  expect(screen.getByRole("alert").textContent).toMatch(status === 401 ? /Phiên đăng nhập/ : /Không thể/);
});

it("R09-T07: apply 409 keeps the draft unchanged and retains the ready image for review", async () => {
  const view = await setup(async req => Response.json(req.path.includes("/jobs/") ? ready : queued),
    async () => Response.json({ error: { code: "revision_conflict", currentRevision: 2 } }, { status: 409 }));
  fireEvent.change(prompt(), { target: { value: "City" } });
  fireEvent.click(generate()); await tick(0);
  const before = view.persistence.snapshot().draft;
  fireEvent.click(screen.getByRole("button", { name: /Gắn vào phần tử/ })); await tick(0);
  expect(view.persistence.snapshot().draft).toEqual(before);
  expect(view.persistence.snapshot().dirty).toBe(false);
  expect(screen.getByRole("button", { name: /Gắn vào phần tử/ })).toBeTruthy();
});

it("R09-T01/T06: a hung apply is bounded to 15s and its late commit cannot replace the draft", async () => {
  let resolve!: (response: Response) => void;
  const view = await setup(async req => Response.json(req.path.includes("/jobs/") ? ready : queued),
    () => new Promise(done => { resolve = done; }));
  fireEvent.change(prompt(), { target: { value: "City" } });
  fireEvent.click(generate()); await tick(0);
  const before = view.persistence.snapshot().draft;
  fireEvent.click(screen.getByRole("button", { name: /Gắn vào phần tử/ }));
  await tick(15000);
  expect(view.persistence.snapshot().phase).not.toBe("saving");
  expect(view.persistence.snapshot().draft).toEqual(before);
  await act(async () => { resolve(Response.json({ ...initial, revision: 2, elements: [{ ...initial.elements[0], assetId }] })); });
  expect(view.persistence.snapshot().draft).toEqual(before);
  expect(vi.getTimerCount()).toBe(0);
});

it("R09-T05: a response for a different target is rejected before polling", async () => {
  const view = await setup(async req => Response.json(req.path.includes("/jobs/") ? ready : { ...queued, targetId: "other-target" }));
  fireEvent.change(prompt(), { target: { value: "City" } });
  fireEvent.click(generate()); await tick(0);
  expect(view.calls.filter(call => call.path.includes("/jobs/"))).toHaveLength(0);
  expect(screen.queryByRole("button", { name: /Gắn vào phần tử/ })).toBeNull();
});

it("R09-T03: abandoning an unknown attempt requires confirmation before a new key is sent", async () => {
  const view = await setup(() => new Promise(() => {}));
  fireEvent.change(prompt(), { target: { value: "City" } });
  fireEvent.click(generate()); await tick(15000);
  fireEvent.click(screen.getByRole("button", { name: "Yêu cầu mới" }));
  expect(screen.getByRole("dialog")).toBeTruthy();
  expect(view.calls.filter(call => call.path.endsWith("/images/generate"))).toHaveLength(1);
  fireEvent.click(screen.getByRole("button", { name: /Xác nhận yêu cầu mới/ }));
  fireEvent.change(prompt(), { target: { value: "Mountains" } });
  fireEvent.click(generate()); await tick(0);
  const posts = view.calls.filter(call => call.path.endsWith("/images/generate"));
  expect(posts).toHaveLength(2);
  expect(posts[1].body).toMatchObject({ prompt: "Mountains" });
  expect((posts[1].body as { idempotencyKey: string }).idempotencyKey).not.toBe((posts[0].body as { idempotencyKey: string }).idempotencyKey);
});

it("R09-T04/T08: a failed outcome-unknown job never offers a mutation retry or a guessed provider label", async () => {
  const view = await setup(async req => Response.json(req.path.includes("/jobs/")
    ? { ...ready, status: "failed", resultAssetId: undefined, errorCode: "outcome_unknown", retryable: false, error: "SECRET upstream stack" } : queued));
  fireEvent.change(prompt(), { target: { value: "City" } });
  fireEvent.click(generate()); await tick(0);
  expect(screen.queryByText(/SECRET upstream|Mock Generator/)).toBeNull();
  expect((generate() as HTMLButtonElement).disabled).toBe(true);
  expect(screen.queryByRole("button", { name: /Thử lại/ })).toBeNull();
  expect(screen.getByRole("status").textContent).toMatch(/chưa xác định/);
  await tick(180000);
  expect(view.calls.filter(call => call.path.endsWith("/images/generate"))).toHaveLength(1);
});

it("R09-T05: ending the verified session aborts an in-flight request before route props catch up", async () => {
  const view = await setup(() => new Promise(() => {}));
  fireEvent.change(prompt(), { target: { value: "City" } }); fireEvent.click(generate());
  act(() => { sessionIdentity.end(); });
  expect(view.calls.find(call => call.path.endsWith("/images/generate"))?.signal?.aborted).toBe(true);
});

it("R09-T04: polling settles before its 1.5s delay, stops at 180s, and can resume with GET only", async () => {
  const view = await setup(async req => Response.json(req.path.includes("/jobs/") ? { ...ready, status: "running", resultAssetId: undefined } : queued));
  fireEvent.change(prompt(), { target: { value: "City" } }); fireEvent.click(generate()); await tick(0);
  const reads = () => view.calls.filter(call => call.path.includes("/jobs/"));
  expect(reads()).toHaveLength(1);
  await tick(1499); expect(reads()).toHaveLength(1);
  await tick(1); expect(reads()).toHaveLength(2);
  await tick(178500);
  expect(screen.getByRole("status").textContent).toMatch(/180/);
  const before = reads().length; await tick(60000); expect(reads()).toHaveLength(before);
  fireEvent.click(screen.getByRole("button", { name: /Kiểm tra trạng thái/ })); await tick(0);
  expect(reads()).toHaveLength(before + 1);
  expect(view.calls.filter(call => call.path.endsWith("/images/generate"))).toHaveLength(1);
});

it.each([401, 503, 422])("R09-T08: upload HTTP %s preserves metadata with a safe recovery error", async status => {
  const view = await setup(async () => Response.json({ error: { message: "SECRET upstream stack" } }, { status }));
  const input = view.container.querySelector('input[type="file"]') as HTMLInputElement;
  fireEvent.change(input, { target: { files: [new File(["png"], "city.png", { type: "image/png" })] } }); await tick(0);
  expect(input.disabled).toBe(false);
  expect(input.files?.[0].name).toBe("city.png");
  expect(screen.queryByText(/SECRET/)).toBeNull();
  expect(screen.getByRole("alert").textContent).toMatch(status === 401 ? /Phiên đăng nhập/ : /Không thể/);
});

it.each(["locked", "removed", "dirty", "revision"])("R09-T07: %s target/doc at apply cannot be overwritten", async kind => {
  const view = await setup(async req => Response.json(req.path.includes("/jobs/") ? ready : queued));
  fireEvent.change(prompt(), { target: { value: "City" } }); fireEvent.click(generate()); await tick(0);
  if (kind === "revision") {
    await act(async () => { await view.persistence.applyUpdate({ ...initial, canvas: { ...initial.canvas, backgroundColor: "#123456" } }); });
  } else {
    const changed = { ...initial, elements: kind === "removed" ? [] : initial.elements.map(element => ({ ...element, locks: { ...element.locks, content: kind === "locked" }, altText: "Unsaved metadata" })) };
    act(() => { view.persistence.updateDraft(changed); });
  }
  const before = view.persistence.snapshot().draft;
  const writes = view.calls.filter(call => call.method === "PUT").length;
  fireEvent.click(screen.getByRole("button", { name: /Gắn vào phần tử/ })); await tick(0);
  expect(view.persistence.snapshot().draft).toEqual(before);
  expect(view.calls.filter(call => call.method === "PUT")).toHaveLength(writes);
});

it.each(["artifact", "key", "asset"])("R09-T05: mismatched %s in a job response cannot become an applicable result", async kind => {
  await setup(async req => Response.json(req.path.includes("/jobs/")
    ? { ...ready, ...(kind === "artifact" ? { artifactId: "artifact-b" } : kind === "key" ? { idempotencyKey: "other-key" } : { resultAssetId: "not-an-asset-id" }) } : queued));
  fireEvent.change(prompt(), { target: { value: "City" } }); fireEvent.click(generate()); await tick(0);
  expect(screen.queryByRole("button", { name: /Gắn vào phần tử/ })).toBeNull();
  expect(screen.getByRole("button", { name: /Kiểm tra trạng thái/ })).toBeTruthy();
});

it("R09-T07: an uploaded asset retains its original revision when props advance", async () => {
  const view = await setup(async () => Response.json({ assetId, projectId, url: `/api/v1/assets/${assetId}` }));
  const input = view.container.querySelector('input[type="file"]') as HTMLInputElement;
  fireEvent.change(input, { target: { files: [new File(["png"], "city.png", { type: "image/png" })] } }); await tick(0);
  await act(async () => { await view.persistence.applyUpdate({ ...initial, canvas: { ...initial.canvas, backgroundColor: "#123456" } }); });
  view.rerender(<ImageGenerationPanel {...view.props} baseRevision={2} />);
  const before = view.persistence.snapshot().draft;
  fireEvent.click(screen.getByRole("button", { name: /Gắn ảnh đã upload/ })); await tick(0);
  expect(view.persistence.snapshot().draft).toEqual(before);
  expect(view.calls.filter(call => call.method === "PUT")).toHaveLength(1);
});

it("R09-T01: creating a missing frame also uses a bounded document commit", async () => {
  const view = await setup(() => new Promise(() => {}), () => new Promise(() => {}));
  view.rerender(<ImageGenerationPanel {...view.props} targetElement={null} />);
  fireEvent.click(screen.getByRole("button", { name: /Thêm khung ảnh vào Canvas/ }));
  await tick(15000);
  expect(view.persistence.snapshot().phase).not.toBe("saving");
  expect(view.persistence.snapshot().draft).toEqual(initial);
  expect(vi.getTimerCount()).toBe(0);
});

it("R09-T06: unmount aborts the pending job read and releases all tracking timers", async () => {
  let resolve!: (response: Response) => void;
  const view = await setup(async req => req.path.includes("/jobs/") ? new Promise(done => { resolve = done; }) : Response.json(queued));
  fireEvent.change(prompt(), { target: { value: "City" } }); fireEvent.click(generate()); await tick(0);
  const read = view.calls.find(call => call.path.includes("/jobs/"))!;
  view.unmount();
  expect(read.signal?.aborted).toBe(true);
  expect(vi.getTimerCount()).toBe(0);
  await act(async () => { resolve(Response.json(ready)); }); await tick(0);
  expect(view.calls.filter(call => call.method === "PUT")).toHaveLength(0);
  expect(vi.getTimerCount()).toBe(0);
});

it("R09-T06: switching artifact during apply releases the store and fences the late server result", async () => {
  let resolve!: (response: Response) => void;
  const view = await setup(async req => Response.json(req.path.includes("/jobs/") ? ready : queued), () => new Promise(done => { resolve = done; }));
  fireEvent.change(prompt(), { target: { value: "City" } }); fireEvent.click(generate()); await tick(0);
  const before = view.persistence.snapshot().draft;
  fireEvent.click(screen.getByRole("button", { name: /Gắn vào phần tử/ }));
  view.rerender(<ImageGenerationPanel {...view.props} artifactId="artifact-b" />);
  await tick(0);
  expect(view.persistence.snapshot().phase).not.toBe("saving");
  expect(vi.getTimerCount()).toBe(0);
  await act(async () => { resolve(Response.json({ ...initial, revision: 2 })); });
  expect(view.persistence.snapshot().draft).toEqual(before);
});
