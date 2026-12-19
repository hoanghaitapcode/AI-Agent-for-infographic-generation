import React, { type ComponentProps } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { NextIntlClientProvider } from "next-intl";
import messages from "../../../messages/en.json";
import { fixture } from "@/features/editor/tests/fixture";
import { ProjectWorkspace } from "./ProjectWorkspace";
import type { Artifact } from "./types";

const router = vi.hoisted(() => ({ push: vi.fn(), replace: vi.fn() }));
vi.mock("next/navigation", () => ({ useRouter: () => router }));
vi.mock("next/link", () => ({ default: ({ children, ...props }: ComponentProps<"a">) => <a {...props}>{children}</a> }));
type Report = (state: import("@/types/navigation").NavigationState) => void;
let report: Report;
vi.mock("@/features/generation/GenerationPage", () => ({
  GenerationPage: ({ onNavigationStateChange }: { onNavigationStateChange: Report }) => {
    React.useEffect(() => { report = onNavigationStateChange; }, [onNavigationStateChange]);
    return <p>Generation ready</p>;
  },
}));
vi.mock("@/features/generation/planning/PlanningWorkspace", () => ({ PlanningWorkspace: ({ onAvailabilityChange }: { onAvailabilityChange?: (available: boolean) => void }) => {
  React.useEffect(() => { onAvailabilityChange?.(true); }, [onAvailabilityChange]);
  return <p>Planning ready</p>;
} }));

const projectId = "11111111-1111-4111-8111-111111111111";
const firstId = "44444444-4444-4444-8444-444444444444";
const secondId = "55555555-5555-4555-8555-555555555555";
const project = { id: projectId, name: "Project", createdAt: "2026-11-16T00:00:00Z", updatedAt: "2026-11-16T00:00:00Z" };
const base = `/api/v1/projects/${projectId}/artifacts`;
let items: Artifact[];
let calls: string[];

beforeEach(() => {
  vi.clearAllMocks(); vi.stubGlobal("React", React);
  calls = [];
  items = [{ ...project, id: firstId, projectId, name: "First", prompt: "", revision: 1 }];
  const request: typeof fetch = async (input, init = {}) => {
    const path = String(input); const method = init.method ?? "GET";
    calls.push(`${method} ${path}`);
    if (path.endsWith("/planning/workspace")) return Response.json({ workspace: { projectId, artifactId: path.includes(firstId) ? firstId : secondId, version: 0 }, articlePlanning: { enabled: false, schemaVersion: 1 } });
    if (path === base) {
      if (method === "POST") {
        const body = JSON.parse(String(init.body)) as { name: string };
        const artifact = { ...items[0], id: secondId, name: body.name }; items.push(artifact);
        return Response.json({ artifact, document: { ...fixture(), documentId: artifact.id } });
      }
      return Response.json({ items });
    }
    if (method === "PATCH") {
      const artifact = items.find(item => path.endsWith(item.id))!;
      Object.assign(artifact, JSON.parse(String(init.body)) as { name: string });
      return Response.json({ artifact });
    }
    if (path.endsWith(projectId)) return Response.json({ project });
    throw new Error(`Unexpected ${method} ${path}`);
  };
  vi.stubGlobal("fetch", request);
});
afterEach(() => { cleanup(); vi.unstubAllGlobals(); });
function view(id?: string) {
  return <NextIntlClientProvider locale="en" messages={messages} timeZone="Asia/Bangkok"><ProjectWorkspace key={projectId} projectId={projectId} artifactId={id} /></NextIntlClientProvider>;
}

it("retains project/list across create navigation and subsequent selection", async () => {
  const ui = render(view(firstId)); await screen.findByText("Generation ready");
  fireEvent.click(screen.getAllByRole("button", { name: "Create design" })[0]);
  fireEvent.change(screen.getByLabelText("Design name", { exact: true }), { target: { value: "Second" } });
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() => expect(router.push).toHaveBeenCalledWith(`${base.replace('/api/v1', '')}/${secondId}`));
  ui.rerender(view(secondId)); await screen.findByRole("heading", { name: "Second" });
  ui.rerender(view(firstId)); await screen.findByRole("heading", { name: "First" });
  expect(calls.filter(call => call === `GET ${base}`)).toHaveLength(1);
  expect(calls.filter(call => call === `GET /api/v1/projects/${projectId}`)).toHaveLength(1);
});

it("does not reread planning on rename or unrelated local renders", async () => {
  render(view(firstId)); await screen.findByText("Generation ready");
  const before = calls.length;
  fireEvent.click(screen.getByRole("button", { name: "Rename First" }));
  fireEvent.change(screen.getByLabelText("Design name", { exact: true }), { target: { value: "Renamed" } });
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  await screen.findByRole("heading", { name: "Renamed" });
  expect(calls.slice(before)).toEqual([`PATCH ${base}/${firstId}`]);
});

it("opens the default artifact without rereading the shared data", async () => {
  const ui = render(view());
  await waitFor(() => expect(router.replace).toHaveBeenCalledWith(`${base.replace('/api/v1', '')}/${firstId}`));
  ui.rerender(view(firstId)); await act(async () => {});
  expect(calls.filter(call => call === `GET ${base}`)).toHaveLength(1);
});

it("uses the analysis tab's own workspace result for tab availability", async () => {
  const ui = render(<NextIntlClientProvider locale="en" messages={messages} timeZone="Asia/Bangkok"><ProjectWorkspace projectId={projectId} artifactId={firstId} mode="analysis" /></NextIntlClientProvider>);
  await screen.findByText("Planning ready");
  ui.rerender(<NextIntlClientProvider locale="en" messages={messages} timeZone="Asia/Bangkok"><ProjectWorkspace projectId={projectId} artifactId={firstId} mode="generate" /></NextIntlClientProvider>);
  await screen.findByText("Generation ready");
  expect(calls.filter(call => call.endsWith("/planning/workspace"))).toHaveLength(0);
});

it.each(["guided edits", "busy action", "shell link"])("guards pending Studio saves with %s", async scenario => {
  items.push({ ...items[0], id: secondId, name: "Second" });
  render(view(firstId));
  await screen.findByText("Generation ready");
  let ack!: (saved: boolean) => void;
  const flush = vi.fn(() => new Promise<boolean>(resolve => { ack = resolve; }));
  act(() => report({ dirty: true, busy: false, flush }));
  fireEvent.click(scenario === "shell link" ? screen.getByRole("link") : screen.getByText("Second"));
  expect(flush).toHaveBeenCalledOnce();
  expect(router.push).not.toHaveBeenCalled();
  act(() => report({ dirty: scenario === "guided edits", busy: scenario === "busy action" }));
  await act(async () => { ack(true); });
  if (scenario === "shell link") expect(router.push).toHaveBeenCalledWith("/projects");
  else expect(router.push).not.toHaveBeenCalled();
  if (scenario === "guided edits") expect(screen.getByRole("dialog")).toBeTruthy();
});
