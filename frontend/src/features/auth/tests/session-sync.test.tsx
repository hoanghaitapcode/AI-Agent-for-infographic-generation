import { useState } from "react";
import { act, cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { renderWithI18n as render } from "@/i18n/testing";
import { Modal } from "@/components/common/Modal";
import { ProtectedWorkspace } from "../components/ProtectedWorkspace";
import { SessionSync } from "../components/SessionSync";
import { useWorkspaceSession } from "../hooks/useWorkspaceSession";
import { sessionIdentity } from "../session-identity";

const router = vi.hoisted(() => ({ replace: vi.fn() }));
vi.mock("next/navigation", () => ({ useRouter: () => router, usePathname: () => "/projects" }));

const owner = { id: "first-user", email: "first@example.com", displayName: "First user" };
const other = { id: "other-user", email: "other@example.com", displayName: "Other user" };
const unauthorized = () => Response.json({ error: { code: "unauthenticated" } }, { status: 401 });

function announceFromAnotherTab(loggedOut: boolean) {
  window.dispatchEvent(new StorageEvent("storage", {
    key: "infocraft:session-change",
    newValue: loggedOut ? "logout:mock" : "login:mock",
  }));
}

function DashboardProbe() {
  const { user } = useWorkspaceSession();
  return user && <p>{user.displayName}</p>;
}

function Draft() {
  const [value, setValue] = useState("");
  return <input aria-label="Draft" value={value} onChange={event => setValue(event.target.value)} />;
}

function DraftPreview() {
  const [open, setOpen] = useState(false);
  return <>
    <button onClick={() => setOpen(true)}>Open preview</button>
    <Modal open={open} onOpenChange={setOpen} title="Draft preview" description="Version detail">
      <p>Private snapshot</p>
    </Modal>
  </>;
}

beforeEach(() => {
  sessionIdentity.invalidate();
  router.replace.mockClear();
});
afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

it("hides the dashboard on remote logout and redirects after the current cookie is rejected", async () => {
  let reply!: (response: Response) => void;
  const delayed = new Promise<Response>(resolve => { reply = resolve; });
  const fetch = vi.fn().mockResolvedValueOnce(Response.json({ user: owner })).mockReturnValueOnce(delayed);
  vi.stubGlobal("fetch", fetch);
  render(<><SessionSync /><DashboardProbe /></>);
  await screen.findByText(owner.displayName);

  act(() => announceFromAnotherTab(true));
  expect(screen.queryByText(owner.displayName)).toBeNull();
  expect(router.replace).not.toHaveBeenCalled();
  expect(sessionIdentity.getSnapshot()).toMatchObject({ known: false, userId: null });
  expect(fetch).toHaveBeenCalledTimes(2);

  reply(unauthorized());
  await waitFor(() => expect(router.replace).toHaveBeenCalledWith("/login?next=%2Fprojects"));
});

it("keeps a protected workspace draft through a failed check and restores it only for the same owner", async () => {
  const fetch = vi.fn()
    .mockResolvedValueOnce(Response.json({ user: owner }))
    .mockResolvedValueOnce(new Response(null, { status: 503 }))
    .mockResolvedValueOnce(Response.json({ user: owner }))
    .mockResolvedValueOnce(Response.json({ user: other }));
  vi.stubGlobal("fetch", fetch);
  render(<><SessionSync /><ProtectedWorkspace returnPath="/projects/workspace"><Draft /></ProtectedWorkspace></>);
  const draft = await screen.findByRole("textbox", { name: "Draft" });
  fireEvent.change(draft, { target: { value: "Private draft" } });

  act(() => announceFromAnotherTab(false));
  await screen.findByRole("alert");
  expect(screen.queryByRole("textbox", { name: "Draft" })).toBeNull();

  fireEvent.click(screen.getByRole("button", { name: "Thử lại" }));
  const resumed = await screen.findByRole("textbox", { name: "Draft" });
  expect(resumed).toBe(draft);
  expect(resumed).toHaveProperty("value", "Private draft");

  act(() => announceFromAnotherTab(false));
  await waitFor(() => expect(sessionIdentity.getSnapshot().userId).toBe(other.id));
  expect(screen.getByRole("textbox", { name: "Draft" })).toHaveProperty("value", "");
  expect(draft.isConnected).toBe(false);
});

it("does not redirect or revive the old owner when a remote check resolves after a newer sign-in", async () => {
  let reply!: (response: Response) => void;
  const delayed = new Promise<Response>(resolve => { reply = resolve; });
  vi.stubGlobal("fetch", vi.fn()
    .mockResolvedValueOnce(Response.json({ user: owner }))
    .mockReturnValueOnce(delayed)
    .mockResolvedValueOnce(Response.json({ user: other })));
  render(<><SessionSync /><DashboardProbe /></>);
  await screen.findByText(owner.displayName);

  act(() => announceFromAnotherTab(true));
  act(() => announceFromAnotherTab(false));
  await screen.findByText(other.displayName);
  await act(async () => { reply(unauthorized()); });
  expect(screen.getByText(other.displayName)).toBeDefined();
  expect(router.replace).not.toHaveBeenCalled();
});

it("hides a private portal while rechecking and restores it for the same owner", async () => {
  let reply!: (response: Response) => void;
  const delayed = new Promise<Response>(resolve => { reply = resolve; });
  vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce(Response.json({ user: owner })).mockReturnValueOnce(delayed));
  render(<><SessionSync /><ProtectedWorkspace returnPath="/projects/workspace"><DraftPreview /></ProtectedWorkspace></>);
  fireEvent.click(await screen.findByRole("button", { name: "Open preview" }));
  expect(screen.getByRole("dialog", { name: "Draft preview" })).toBeDefined();
  expect(screen.getByText("Private snapshot")).toBeDefined();

  act(() => announceFromAnotherTab(false));
  expect(screen.queryByText("Private snapshot")).toBeNull();
  expect(screen.queryByRole("dialog", { name: "Draft preview" })).toBeNull();

  reply(Response.json({ user: owner }));
  expect(await screen.findByRole("dialog", { name: "Draft preview" })).toBeDefined();
  expect(screen.getByText("Private snapshot")).toBeDefined();
});
