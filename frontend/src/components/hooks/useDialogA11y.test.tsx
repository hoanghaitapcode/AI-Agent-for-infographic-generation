import { renderWithI18n as render } from "@/i18n/testing";
import { cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { useDialogA11y } from "./useDialogA11y";

afterEach(cleanup);

function Harness({ open, onClose }: { open: boolean; onClose: () => void }) {
  const dialogRef = useDialogA11y(open, onClose);
  if (!open) return <button type="button">opener</button>;
  return (
    <div>
      <button type="button">outside</button>
      <div ref={dialogRef} role="dialog" aria-modal="true" tabIndex={-1}>
        <button type="button">first</button>
        <button type="button">last</button>
      </div>
    </div>
  );
}

it("moves focus into the dialog on open and restores it on close", () => {
  const opener = document.createElement("button");
  document.body.appendChild(opener);
  opener.focus();
  const onClose = vi.fn();
  const view = render(<Harness open onClose={onClose} />);
  const first = screen.getByRole("button", { name: "first" }) as HTMLElement;
  expect(document.activeElement).toBe(first);
  view.unmount();
  expect(document.activeElement).toBe(opener);
  opener.remove();
});

it("closes on Escape", () => {
  const onClose = vi.fn();
  render(<Harness open onClose={onClose} />);
  fireEvent.keyDown(document, { key: "Escape" });
  expect(onClose).toHaveBeenCalledTimes(1);
});

it("traps Tab at the last focusable and Shift+Tab at the first", () => {
  render(<Harness open onClose={() => {}} />);
  const first = screen.getByRole("button", { name: "first" }) as HTMLElement;
  const last = screen.getByRole("button", { name: "last" }) as HTMLElement;
  last.focus();
  fireEvent.keyDown(document, { key: "Tab" });
  expect(document.activeElement).toBe(first);
  fireEvent.keyDown(document, { key: "Tab", shiftKey: true });
  expect(document.activeElement).toBe(last);
});
