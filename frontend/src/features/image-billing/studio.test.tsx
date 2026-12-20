import { act, cleanup, fireEvent, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { renderWithI18n as render } from "@/i18n/testing";
import { GenerationPage } from "@/features/generation/GenerationPage";
import { fixture } from "@/features/editor/tests/fixture";
import { sessionIdentity } from "@/features/auth/session-identity";
import { imageBillingCopy } from "./copy";
import type { ImageProvider } from "./model";

vi.mock("next/navigation", () => ({ useRouter: () => ({ push, replace }) }));
const push = vi.fn();
const replace = vi.fn();
const projectId = "11111111-1111-4111-8111-111111111111";
const artifactId = "44444444-4444-4444-8444-444444444444";
const keyId = "55555555-5555-4555-8555-555555555555";
const project = { id: projectId, name: "Studio", createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-01T00:00:00Z" };
const labels = imageBillingCopy.vi;
const imageBilling = { source: "user", provider: "openai", credentialId: keyId } as const;

const analysisId = "66666666-6666-4666-8666-666666666666";
const recommendations = [
  { layoutId: "linear-progression", variantId: "process", styleId: "chalkboard", reason: "Có thứ tự." },
  { layoutId: "bento-grid", styleId: "origami", reason: "Mỗi công đoạn có một thẻ." },
  { layoutId: "hub-spoke", styleId: "craft-handmade", reason: "Các ý liên quan." },
];
const review = () => Response.json({ analysisId, recommendations });

type Setup = {
  analyze?: (body: { prompt: string; locale: string }) => Response | Promise<Response>;
  platform?: "real" | "unavailable";
  providers?: ImageProvider[];
  keyStatus?: "active" | "revoked";
  credentialStatus?: number;
  enqueue?: (body: Record<string, unknown>) => Promise<Response>;
};

async function loadStudio({
  analyze, platform = "real", providers, keyStatus = "active", credentialStatus = 200, enqueue,
}: Setup) {
  const posts: Record<string, unknown>[] = [];
  const credentialRequests: string[] = [];
  let prompt = "";
  const drafts: Record<string, unknown>[] = [];
  const fetcher: typeof fetch = async (url, options) => {
    const path = String(url);
    const method = options?.method ?? "GET";
    const body = typeof options?.body === "string" ? JSON.parse(options.body) : undefined;
    if (path.endsWith("/auth/me")) return Response.json({ user: { id: projectId, displayName: "User", email: "demo@example.com" } });
    if (path.endsWith("/capabilities")) return Response.json({
      providerMode: platform, imageGeneration: {
        providerMode: platform, available: platform === "real", byokProviders: providers,
        styles: [
          { id: "chalkboard", vi: "Bảng phấn", en: "Chalkboard", group: 2, recommendedLayout: "linear-progression" },
          { id: "origami", vi: "Gấp giấy", en: "Origami", group: 1, recommendedLayout: "bento-grid" },
          { id: "craft-handmade", vi: "Thủ công", en: "Handmade", group: 1, recommendedLayout: "hub-spoke" },
        ],
        layouts: [
          { id: "linear-progression", vi: "Tuần tự", en: "Linear", instruction: "Trục.", variants: [
            { id: "process", vi: "Các bước", en: "Process", instruction: "Đánh số." },
            { id: "timeline", vi: "Thời gian", en: "Timeline", instruction: "Ghi ngày." },
          ] },
          { id: "bento-grid", vi: "Lưới", en: "Grid", instruction: "Dùng lưới." },
          { id: "hub-spoke", vi: "Tỏa nhánh", en: "Hub", instruction: "Nối vào tâm." },
        ],
      },
    });
    if (path.endsWith("/me/image-credentials")) {
      credentialRequests.push(method);
      if (credentialStatus !== 200) return new Response(null, { status: credentialStatus });
      return Response.json({ credentials: [{ id: keyId, provider: "openai", label: "Cá nhân", status: keyStatus }] });
    }
    if (path.endsWith(`/projects/${projectId}`)) return Response.json({ project });
    if (path.endsWith("/document")) return Response.json({ ...fixture(), documentId: artifactId });
    if (path.endsWith(`/artifacts/${artifactId}`)) {
      if (method === "PATCH") { prompt = body.prompt; drafts.push(body); }
      return Response.json({ artifact: { id: artifactId, projectId, prompt, ...drafts.at(-1) } });
    }
    if (path.endsWith("/jobs/latest")) return Response.json({ job: null });
    if (path.endsWith(`/projects/${projectId}/images/suggest-designs`) && analyze) return analyze(body);
    if (path.endsWith("/images/generate")) {
      posts.push(body);
      return enqueue ? enqueue(body) : new Promise<Response>(() => {});
    }
    return new Response(null, { status: 404 });
  };
  vi.stubGlobal("fetch", fetcher);
  await act(async () => { render(<GenerationPage projectId={projectId} artifactId={artifactId} embedded />); });
  return { posts, credentialRequests, drafts };
}

const tick = async (ms = 0) => { await act(async () => { await vi.advanceTimersByTimeAsync(ms); }); };
const promptInput = () => screen.getByLabelText<HTMLTextAreaElement>("Bạn muốn tạo hình ảnh gì?");
const source = () => screen.getByRole<HTMLSelectElement>("combobox", { name: labels.source });
const submit = () => screen.getByRole<HTMLButtonElement>("button", { name: "Tạo 1 ảnh" });
const fillPrompt = () => fireEvent.change(promptInput(), { target: { value: "Minh họa vùng biển" } });
const selectPersonal = () => {
  fireEvent.change(source(), { target: { value: "openai" } });
  fireEvent.change(screen.getByRole("combobox", { name: labels.credential }), { target: { value: keyId } });
};

beforeEach(() => { vi.useFakeTimers(); sessionStorage.clear(); localStorage.clear(); });
afterEach(() => { cleanup(); sessionIdentity.end(); vi.useRealTimers(); vi.unstubAllGlobals(); });

it("offers three designs without creating a job, changing the prompt, or sending billing details", async () => {
  const analyze = vi.fn(review);
  const view = await loadStudio({ analyze, providers: ["openai"] });
  await tick();
  selectPersonal();
  const prompt = "Nhựa được thu gom, sau đó nung để tạo hạt.";
  fireEvent.change(promptInput(), { target: { value: prompt } });
  fireEvent.click(screen.getByRole("button", { name: "Gợi ý thiết kế" }));
  await tick();
  expect(analyze).toHaveBeenCalledWith({ prompt, locale: "vi" });
  const cards = within(screen.getByRole("region", { name: "Thiết kế đề xuất" }));
  expect(cards.getAllByRole("button", { pressed: false })).toHaveLength(3);
  expect(cards.getByText("Mỗi công đoạn có một thẻ.")).toBeTruthy();
  expect(screen.getByLabelText<HTMLSelectElement>("Bố cục infographic").value).toBe("");
  expect(promptInput().value).toBe(prompt);
  expect(view.posts).toHaveLength(0);
});

it("keeps suggestions closed after clearing and replacing the prompt", async () => {
  await loadStudio({});
  await tick();
  fillPrompt();
  fireEvent.click(screen.getByRole("button", { name: "Gợi ý thiết kế" }));
  await tick();
  expect(screen.getByRole("button", { name: "Ẩn gợi ý" })).toBeTruthy();
  fireEvent.change(promptInput(), { target: { value: "" } });
  expect(screen.getByRole<HTMLButtonElement>("button", { name: "Gợi ý thiết kế" }).disabled).toBe(true);
  fireEvent.change(promptInput(), { target: { value: "8 kỹ năng thời đại số" } });
  expect(screen.queryByRole("button", { name: /Tỏa nhánh/ })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Gợi ý thiết kế" }));
  await tick();
  expect(screen.getByRole("button", { name: /Tỏa nhánh/ })).toBeTruthy();
});

it("summarizes the current prompt before suggestions and closes on edits", async () => {
  await loadStudio({});
  await tick();
  fireEvent.change(promptInput(), { target: { value: 'Tạo infographic về "Kỹ năng số"\n1. Học tập\n2. Giao tiếp' } });
  fireEvent.click(screen.getByRole("button", { name: "Gợi ý thiết kế" }));
  await tick();
  expect(screen.getByText("Chủ đề chính và các ý liên quan · 2 mục")).toBeTruthy();
  const firstDesign = within(screen.getByRole("region", { name: "Thiết kế đề xuất" })).getAllByRole("button")[0];
  expect(screen.getByText("Kỹ năng số").compareDocumentPosition(firstDesign) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  fireEvent.change(promptInput(), { target: { value: "So sánh hai phương án" } });
  expect(screen.queryByText("Tóm tắt nội dung")).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Gợi ý thiết kế" }));
  await tick();
  expect(screen.getByText("So sánh, đối chiếu")).toBeTruthy();
});

it("suggests a hub for skills and applies it only after selection", async () => {
  const view = await loadStudio({});
  await tick();
  const suggest = screen.getByRole<HTMLButtonElement>("button", { name: "Gợi ý thiết kế" });
  expect(suggest.disabled).toBe(true);
  fireEvent.change(promptInput(), { target: { value: "8 kỹ năng thời đại số" } });
  fireEvent.click(suggest);
  await tick();
  expect(view.posts).toHaveLength(0);
  fireEvent.click(screen.getByRole("button", { name: /Tỏa nhánh/ }));
  expect(screen.getByLabelText<HTMLSelectElement>("Bố cục infographic").value).toBe("hub-spoke");
  fireEvent.click(submit());
  await tick();
  expect(view.posts[0]).toMatchObject({ prompt: "8 kỹ năng thời đại số", layoutId: "hub-spoke" });
});

it.each(["platform", "user"])("sends the chosen layout once with %s billing", async billing => {
  const view = await loadStudio({ providers: ["openai"] });
  await tick();
  const picker = screen.getByRole("combobox", { name: "Bố cục infographic" });
  fireEvent.change(picker, { target: { value: "bento-grid" } });
  expect(submit().disabled).toBe(true);
  fillPrompt();
  fireEvent.change(picker, { target: { value: "" } });
  expect(promptInput().value).toBe("Minh họa vùng biển");
  fireEvent.change(picker, { target: { value: "bento-grid" } });
  if (billing === "user") selectPersonal();
  fireEvent.click(submit());
  await tick();
  expect(view.posts).toHaveLength(1);
  expect(view.posts[0]).toMatchObject({ prompt: "Minh họa vùng biển", layoutId: "bento-grid" });
  expect(view.posts[0].imageBilling).toEqual(billing === "user" ? imageBilling : undefined);
});

it("keeps old platform requests free of imageBilling when the credential API is absent", async () => {
  const view = await loadStudio({ providers: ["openai"], credentialStatus: 404 });
  await tick();
  expect(screen.queryByRole("combobox", { name: labels.source })).toBeNull();
  expect(view.credentialRequests).toEqual(["GET"]);
  fillPrompt();
  fireEvent.click(submit());
  await tick();
  expect(view.posts).toHaveLength(1);
  expect(view.posts[0]).not.toHaveProperty("imageBilling");
  expect(view.posts[0]).toHaveProperty("size");
});

it("allows a configured OpenAI key when platform is off and sends no GPTi2 options", async () => {
  const view = await loadStudio({ providers: ["openai"], platform: "unavailable", enqueue: async () =>
    Response.json({ error: { code: "image_credential_not_found", message: "DO NOT DISPLAY" } }, { status: 404 }),
  });
  await tick();
  fillPrompt();
  expect(submit().disabled).toBe(true);
  expect(screen.getByRole<HTMLOptionElement>("option", { name: labels.providers.gemini }).disabled).toBe(true);
  selectPersonal();
  // Personal Generate remains available without implicitly enabling platform Edit.
  expect(screen.getByLabelText<HTMLInputElement>("Tải ảnh nguồn").disabled).toBe(true);
  expect(screen.getByText(/Dùng khóa “Cá nhân”. Chi phí do OpenAI API tính./)).toBeTruthy();
  expect(submit().textContent).not.toContain("₫");
  expect(submit().getAttribute("aria-describedby")).toBeTruthy();
  expect(document.getElementById(submit().getAttribute("aria-describedby")!)?.textContent).toContain("OpenAI API tính phí");
  fireEvent.click(submit());
  await tick();

  expect(view.posts).toHaveLength(1);
  expect(view.posts[0].imageBilling).toEqual(imageBilling);
  expect(view.posts[0]).not.toHaveProperty("size");
  expect(view.posts[0]).not.toHaveProperty("quality");
  expect(promptInput().value).toBe("Minh họa vùng biển");
  expect(screen.getByText(/Khóa đã chọn không dùng được/)).toBeTruthy();
  expect(screen.queryByText("DO NOT DISPLAY")).toBeNull();
  expect(source().value).toBe("openai");
});

it("recovers a lost response after reload with the exact personal binding, even when revoked", async () => {
  const first = await loadStudio({ providers: ["openai"], analyze: review });
  await tick();
  fillPrompt();
  selectPersonal();
  fireEvent.click(screen.getByRole("button", { name: "Gợi ý thiết kế" }));
  await tick();
  fireEvent.click(screen.getByRole("button", { name: /Tỏa nhánh/ }));
  fireEvent.click(submit());
  await tick();
  await tick(15000);
  expect(first.posts).toHaveLength(1);
  expect(first.posts[0]).toMatchObject({ imageBilling, locale: "vi", layoutId: "hub-spoke", styleId: "craft-handmade" });

  cleanup();
  const afterReload = await loadStudio({ providers: ["openai"], platform: "unavailable", keyStatus: "revoked",
    enqueue: async () => Response.json({ error: { code: "image_credential_not_found" } }, { status: 404 }),
  });
  await tick();
  expect(afterReload.posts).toHaveLength(0);
  const retry = screen.getByRole<HTMLButtonElement>("button", { name: "Thử lại yêu cầu cũ" });
  expect(retry.disabled).toBe(false);
  fireEvent.click(retry);
  await tick();
  expect(afterReload.posts).toEqual(first.posts);
  expect(source().value).toBe("openai");
  expect(submit().disabled).toBe(true);
  expect(promptInput().value).toBe("Minh họa vùng biển");
});

it("keeps the chosen design when the user adjusts a design or closes the panel", async () => {
  const analyze = vi.fn(review);
  const view = await loadStudio({ analyze });
  await tick();
  fireEvent.change(promptInput(), { target: { value: "Tái chế nhựa" } });
  fireEvent.click(screen.getByRole("button", { name: "Gợi ý thiết kế" }));
  await tick();
  const choice = screen.getByRole("button", { name: /Tuần tự · Các bước/ });
  fireEvent.click(choice);
  expect(choice.getAttribute("aria-pressed")).toBe("true");
  expect(screen.getByRole("button", { name: "Bảng phấn", pressed: true })).toBeTruthy();
  const variant = screen.getByLabelText<HTMLSelectElement>("Biến thể bố cục");
  expect(variant.value).toBe("process");
  fireEvent.change(variant, { target: { value: "timeline" } });
  expect(choice.getAttribute("aria-pressed")).toBe("false");
  fireEvent.click(screen.getByRole("button", { name: "Gấp giấy" }));
  fireEvent.click(screen.getByRole("button", { name: "Ẩn gợi ý" }));
  fireEvent.click(screen.getByRole("button", { name: "Gợi ý thiết kế" }));
  expect(analyze).toHaveBeenCalledTimes(1);
  fireEvent.click(screen.getByRole("button", { name: "Ẩn gợi ý" }));
  fireEvent.click(submit());
  await tick();
  const draft = { prompt: "Tái chế nhựa", layoutId: "linear-progression", variantId: "timeline", styleId: "origami" };
  expect(view.drafts.at(-1)).toEqual(draft);
  expect(view.posts[0]).toMatchObject({ ...draft, locale: "vi" });
  expect(view.posts[0]).not.toHaveProperty("analysisId");
});

it("detaches a completed analysis on edits without clearing the user's choices", async () => {
  const view = await loadStudio({ analyze: review });
  await tick();
  fillPrompt();
  fireEvent.click(screen.getByRole("button", { name: "Gợi ý thiết kế" }));
  await tick();
  fireEvent.click(screen.getByRole("button", { name: /Tuần tự · Các bước/ }));
  const prompt = "Dự báo thời tiết mới";
  fireEvent.change(promptInput(), { target: { value: prompt } });
  expect(screen.queryByRole("region", { name: "Thiết kế đề xuất" })).toBeNull();
  fireEvent.click(submit());
  await tick();
  expect(view.posts[0]).toMatchObject({ prompt, locale: "vi", layoutId: "linear-progression", variantId: "process", styleId: "chalkboard" });
  expect(view.posts[0]).not.toHaveProperty("analysisId");
});

it("submits the current design once and dismisses pending suggestions on Generate", async () => {
  let finish!: (value: Response) => void;
  const view = await loadStudio({ analyze: () => new Promise(resolve => { finish = resolve; }) });
  await tick();
  fillPrompt();
  fireEvent.click(screen.getByRole("button", { name: "Gợi ý thiết kế" }));
  await tick();
  fireEvent.change(screen.getByLabelText("Bố cục infographic"), { target: { value: "bento-grid" } });
  fireEvent.blur(promptInput());
  const button = submit();
  fireEvent.click(button);
  fireEvent.click(button);
  await tick();
  expect(view.posts).toHaveLength(1);
  expect(view.drafts).toHaveLength(1);
  expect(view.posts[0]).toMatchObject({ prompt: "Minh họa vùng biển", layoutId: "bento-grid" });
  expect(view.posts[0]).not.toHaveProperty("analysisId");
  finish(review());
  await tick();
  expect(screen.queryByText("Có thứ tự.")).toBeNull();
});

it("fences a late design response as soon as the prompt changes", async () => {
  let finish!: (value: Response) => void;
  const view = await loadStudio({ analyze: () => new Promise(resolve => { finish = resolve; }) });
  await tick();
  fillPrompt();
  fireEvent.click(screen.getByRole("button", { name: "Gợi ý thiết kế" }));
  await tick();
  expect(submit().disabled).toBe(false);
  fireEvent.change(promptInput(), { target: { value: "Bảo vệ rừng" } });
  finish(review());
  await tick();
  expect(screen.queryByText("Có thứ tự.")).toBeNull();
  fireEvent.click(submit());
  await tick();
  expect(view.posts[0]).not.toHaveProperty("analysisId");
});

it.each([undefined, analysisId])("labels rule-based designs independently of their analysis ID (%s)", async id => {
  const view = await loadStudio({ analyze: () => Response.json({ recommendations, fallback: true, analysisId: id }) });
  await tick();
  fillPrompt();
  fireEvent.click(screen.getByRole("button", { name: "Gợi ý thiết kế" }));
  await tick();
  expect(screen.getByText("Theo quy tắc có sẵn")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: /Mỗi công đoạn/ }));
  fireEvent.click(screen.getByRole("button", { name: "Ẩn gợi ý" }));
  fireEvent.click(submit());
  await tick();
  expect(view.posts[0]).toMatchObject({ layoutId: "bento-grid", styleId: "origami" });
  expect(view.posts[0]).not.toHaveProperty("analysisId");
});

it("saves and generates a full Unicode prompt independently of layout and variant", async () => {
  const view = await loadStudio({});
  await tick();
  const prompt = "ạ".repeat(9999) + "🌱";
  fireEvent.change(promptInput(), { target: { value: prompt + "x" } });
  fireEvent.change(screen.getByLabelText("Bố cục infographic"), { target: { value: "linear-progression" } });
  fireEvent.change(screen.getByLabelText("Biến thể bố cục"), { target: { value: "process" } });
  await tick(2000);
  expect(promptInput().value).toBe(prompt + "x");
  expect(submit().disabled).toBe(true);
  expect(view.drafts).toHaveLength(0);
  fireEvent.change(promptInput(), { target: { value: prompt } });
  await tick(2000);
  const draft = { prompt, layoutId: "linear-progression", variantId: "process" };
  expect(promptInput().value).toBe(prompt);
  expect(view.drafts.at(-1)).toEqual(draft);
  fireEvent.click(submit());
  await tick();
  expect(view.posts[0]).toMatchObject(draft);
});

it("waits through the server's 25-second analysis window before falling back", async () => {
  const view = await loadStudio({
    analyze: () => new Promise(resolve => setTimeout(() => resolve(review()), 24_900)),
  });
  await tick();
  fillPrompt();
  fireEvent.click(screen.getByRole("button", { name: "Gợi ý thiết kế" }));
  await tick(24_900);
  expect(screen.getByText("Có thứ tự.")).toBeTruthy();
  expect(view.posts).toHaveLength(0);
  fireEvent.click(submit());
  await tick();
  expect(view.posts[0]).toMatchObject({ locale: "vi" });
});
