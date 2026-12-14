// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { ImageBillingSelect } from "./ImageBillingSelect";
import { ImageCredentialsPanel } from "./ImageCredentialsPanel";
import { imageBillingCopy } from "./copy";
import type { ImageCredentialsState } from "./model";

const credentials: ImageCredentialsState = {
  status: "ready",
  credentials: [
    { id: "active-one", provider: "openai", label: "Office", status: "active" },
    { id: "revoked-one", provider: "openai", label: "Retired", status: "revoked" },
  ],
};
const labels = imageBillingCopy.en;
afterEach(cleanup);

it("keeps a revoked selection invalid and only offers active matching keys", () => {
  const change = vi.fn();
  render(<ImageBillingSelect
    credentials={credentials}
    value={{ source: "user", provider: "openai", credentialId: "revoked-one" }}
    platformAvailable
    onChange={change}
    onManageCredentials={vi.fn()}
    labels={labels}
  />);

  const keyField = screen.getByRole<HTMLSelectElement>("combobox", { name: labels.credential });
  expect(keyField.value).toBe("");
  expect(keyField.getAttribute("aria-invalid")).toBe("true");
  expect(screen.queryByRole("option", { name: "Retired" })).toBeNull();
  expect(screen.getByRole("status").textContent).toBe(labels.issues.unavailableCredential);
  expect(change).not.toHaveBeenCalled();

  fireEvent.change(keyField, { target: { value: "active-one" } });
  expect(change).toHaveBeenCalledWith({ source: "user", provider: "openai", credentialId: "active-one" });
});

it("does not submit the surrounding generation form when managing keys", () => {
  const manage = vi.fn();
  const submit = vi.fn(event => event.preventDefault());
  render(<form onSubmit={submit}>
    <ImageBillingSelect
      credentials={{ status: "ready", credentials: [] }}
      value={{ source: "user", provider: "gemini", credentialId: null }}
      platformAvailable
      onChange={vi.fn()}
      onManageCredentials={manage}
      labels={labels}
    />
  </form>);
  const opener = screen.getByRole("button", { name: labels.addCredential });
  fireEvent.click(opener);
  expect(manage).toHaveBeenCalledWith("gemini", opener);
  expect(submit).not.toHaveBeenCalled();
});

it("clears the submitted key and does not reveal the error from a failed request", async () => {
  const add = vi.fn().mockRejectedValue(new Error("do-not-display"));
  const { rerender } = render(<ImageCredentialsPanel
    accountScopeKey="owner-a"
    state={credentials}
    onAdd={add}
    onRevoke={vi.fn()}
    labels={labels}
  />);
  const labelInput = screen.getByRole<HTMLInputElement>("textbox", { name: labels.keyLabel });
  const apiKey = screen.getByLabelText<HTMLInputElement>(labels.apiKey);
  fireEvent.change(labelInput, { target: { value: "Test" } });
  fireEvent.change(apiKey, { target: { value: "fake-test-only" } });
  fireEvent.submit(screen.getByRole("form", { name: labels.addCredential }));
  expect(add).toHaveBeenCalledWith({ provider: "openai", label: "Test", apiKey: "fake-test-only" });
  expect(apiKey.value).toBe("");
  expect((await screen.findByRole("alert")).textContent).toBe(labels.addFailed);
  expect(labelInput.value).toBe("Test");
  expect(screen.queryByText(/do-not-display/)).toBeNull();

  rerender(<ImageCredentialsPanel
    accountScopeKey="owner-b"
    state={{ status: "loading" }}
    onAdd={add}
    onRevoke={vi.fn()}
    labels={labels}
  />);
  expect(screen.getByRole<HTMLInputElement>("textbox", { name: labels.keyLabel }).value).toBe("");
  expect(screen.queryByText("Office")).toBeNull();
});

it("asks for inline confirmation before revoking the named key", async () => {
  const revoke = vi.fn().mockResolvedValue(undefined);
  render(<ImageCredentialsPanel
    accountScopeKey="owner-a"
    state={credentials}
    onAdd={vi.fn()}
    onRevoke={revoke}
    labels={labels}
  />);
  const trigger = screen.getByRole("button", { name: labels.revokeAction("Office") });
  fireEvent.click(trigger);
  expect(revoke).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: labels.cancel }));
  expect(document.activeElement).toBe(trigger);

  fireEvent.click(trigger);
  fireEvent.click(screen.getByRole("button", { name: labels.confirm }));
  await screen.findByText(labels.revokedNotice);
  expect(revoke).toHaveBeenCalledExactlyOnceWith("active-one");
});
