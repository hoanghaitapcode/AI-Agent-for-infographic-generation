import React, { type ComponentProps, type ReactNode } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { renderWithI18n as render } from "@/i18n/testing";
import { fixture } from "@/features/editor/tests/fixture";
import type { DocumentSpec } from "@/features/editor/types";
import { sessionIdentity } from "@/features/auth/session-identity";
import { ProjectList } from "./ProjectList";

const router = vi.hoisted(() => ({ push: vi.fn(), replace: vi.fn() }));
const notify = vi.hoisted(() => vi.fn());
vi.mock("next/navigation", () => ({ useRouter: () => router }));
vi.mock("next/link", () => ({ default: ({ children, ...props }: ComponentProps<"a">) => <a {...props}>{children}</a> }));
vi.mock("@/components/ui/toast", () => ({ useToast: () => notify }));
vi.mock("@/components/common/Reveal", () => ({ Reveal: ({ children }: { children: ReactNode }) => <>{children}</> }));
const first = "11111111-1111-4111-8111-111111111111";
const second = "22222222-2222-4222-8222-222222222222";
let calls: string[];
let previews: Record<string, unknown[]>;
let documents: Record<string, DocumentSpec>;
beforeEach(() => {
  vi.stubGlobal("React", React); sessionIdentity.begin("preview-owner"); calls = [];
  previews = {};
  documents = {};
  let items = [first, second].map((id, index) => ({ id, name: index ? "Beta" : "Alpha", createdAt: "2026-11-16T00:00:00Z", updatedAt: "2026-11-16T00:00:00Z" }));
  const request: typeof fetch = async (input, init = {}) => {
    const path = String(input); const method = init.method ?? "GET"; calls.push(`${method} ${path}`);
    if (method === "DELETE") { items = items.filter(item => !path.endsWith(item.id)); return new Response(null, { status: 204 }); }
    if (path.includes("/projects?")) return Response.json({ items, limit: 12, offset: 0 });
    if (path.endsWith("/artifacts")) return Response.json({ items: previews[path.split("/").at(-2)!] ?? [] });
    if (path.endsWith("/document")) return Response.json(documents[path] ?? { ...fixture(), elements: [] });
    throw new Error(`Unexpected ${method} ${path}`);
  };
  vi.stubGlobal("fetch", request);
});
afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

it("search/clear reuses previews and never rereads the collection", async () => {
  const ui = render(<ProjectList />);
  await waitFor(() => expect(calls.filter(call => call.endsWith("/document"))).toHaveLength(2));
  ui.rerender(<ProjectList query="Alpha" />);
  ui.rerender(<ProjectList />);
  await waitFor(() => expect(screen.getAllByText("Chưa có nội dung")).toHaveLength(2));
  expect(calls.filter(call => call === `GET /api/v1/projects/${second}/document`)).toHaveLength(1);
  expect(calls.filter(call => call.includes("/projects?"))).toHaveLength(1);
});

it("deletes locally while retaining other cards and previews", async () => {
  render(<ProjectList />);
  await waitFor(() => expect(calls.filter(call => call.endsWith("/document"))).toHaveLength(2));
  const card = screen.getByRole("heading", { name: "Alpha" }).closest("article")!;
  fireEvent.click(card.querySelector("summary")!);
  fireEvent.click(within(card).getByRole("button", { name: "Xóa" }));
  fireEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Xóa" }));
  await waitFor(() => expect(screen.queryByRole("heading", { name: "Alpha" })).toBeNull());
  expect(screen.getByRole("heading", { name: "Beta" })).toBeTruthy();
  expect(calls.filter(call => call.includes("/projects?"))).toHaveLength(1);
  expect(calls.filter(call => call === `GET /api/v1/projects/${second}/document`)).toHaveLength(1);
});

it("uses a saved infographic even when the newest design has no image", async () => {
  const assetId = "33333333-3333-4333-8333-333333333333";
  previews[first] = [{ id: "newer" }, { id: "older", previewAssetId: assetId }];
  render(<ProjectList />);
  const thumbnail = await screen.findByRole("link", { name: "Mở dự án Alpha" });
  const card = thumbnail.closest("article")!;
  const image = thumbnail.querySelector("img")!;
  expect(new URL(image.src).pathname).toBe(`/api/v1/assets/${assetId}`);
  expect(calls).not.toContain(`GET /api/v1/projects/${first}/document`);
  fireEvent.error(image);
  expect(within(card).getByRole("button", { name: "Tải lại ảnh xem trước" })).toBeTruthy();
});

it("previews text saved inside a design even without image metadata", async () => {
  const spec = fixture();
  previews[first] = [{ id: "text-design" }];
  documents[`/api/v1/projects/${first}/artifacts/text-design/document`] = {
    ...spec, elements: spec.elements.filter(element => element.kind === "text"),
  };
  render(<ProjectList />);
  expect(await screen.findByRole("img", { name: "Alpha" })).toBeTruthy();
  expect(calls).not.toContain(`GET /api/v1/projects/${first}/document`);
});
