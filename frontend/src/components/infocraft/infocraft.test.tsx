import { existsSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import {
  Button,
  Input,
  ContentComposer,
  Modal,
  StylePicker,
  ProposalLayout,
  FileUploader,
  Tooltip,
} from "./index";
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const reference = resolve(
  process.cwd(),
  "../docs/infocraft-team/design-system",
);
it.skipIf(!existsSync(reference))("ships the reviewed CSS and fonts", () => {
  for (const file of [
    "tokens.css",
    "components.css",
    "fonts/400.ttf",
    "fonts/600.ttf",
    "fonts/Italic.ttf",
  ]) {
    expect(
      readFileSync(resolve(import.meta.dirname, "theme", file)).equals(
        readFileSync(resolve(reference, file)),
      ),
      file,
    ).toBe(true);
  }
});
it("links errors to the right input", () => {
  render(
    <>
      <Input label="Tên" error="Bắt buộc" />
      <Input label="Email" />
    </>,
  );
  const field = screen.getByLabelText("Tên");
  expect(field.getAttribute("aria-invalid")).toBe("true");
  expect(field.getAttribute("aria-describedby")).toBe(
    screen.getByRole("alert").id,
  );
  expect(field.id).not.toBe(screen.getByLabelText("Email").id);
});
it("prevents repeated actions while loading", () => {
  const click = vi.fn();
  render(
    <Button loading onClick={click}>
      Lưu
    </Button>,
  );
  fireEvent.click(screen.getByRole("button"));
  expect(click).not.toHaveBeenCalled();
});
const composer = {
  value: "",
  keep: false,
  onKeepChange: vi.fn(),
  onValueChange: vi.fn(),
  onSubmit: vi.fn(),
};
it.each(["pending", "error"] as const)(
  "blocks a %s source even with text",
  (status) => {
    render(
      <ContentComposer
        {...composer}
        value="abc"
        sources={[{ id: "1", name: "PDF", status }]}
      />,
    );
    expect(screen.getByText("Xem đề xuất").matches(":disabled")).toBe(true);
  },
);
it("requires source confirmation only when preserving text", () => {
  const source = { id: "1", name: "PDF", status: "ready" as const };
  const props = {
    ...composer,
    webAction: <Button>Web</Button>,
    sources: [source],
  };
  const { rerender } = render(<ContentComposer {...props} />);
  const submit = screen.getByText("Xem đề xuất");
  expect(submit.matches(":disabled")).toBe(false);
  expect(screen.getByText("Web")).toBeTruthy();
  rerender(<ContentComposer {...props} keep />);
  expect(screen.queryByText("Web")).toBeNull();
  expect(submit.matches(":disabled")).toBe(true);
  rerender(
    <ContentComposer
      {...props}
      keep
      sources={[{ ...source, confirmed: true }]}
    />,
  );
  expect(submit.matches(":disabled")).toBe(false);
});
it("preserves Enter and IME composition and accepts both shortcuts", () => {
  const onSubmit = vi.fn();
  const { rerender } = render(
    <ContentComposer {...composer} value=" " onSubmit={onSubmit} />,
  );
  const field = screen.getByLabelText("Nội dung");
  fireEvent.keyDown(field, { key: "Enter", ctrlKey: true });
  rerender(<ContentComposer {...composer} value="idea" onSubmit={onSubmit} />);
  fireEvent.keyDown(field, { key: "Enter" });
  fireEvent.keyDown(field, { key: "Enter", ctrlKey: true, isComposing: true });
  expect(onSubmit).not.toHaveBeenCalled();
  fireEvent.keyDown(field, { key: "Enter", ctrlKey: true });
  fireEvent.keyDown(field, { key: "Enter", metaKey: true });
  expect(onSubmit).toHaveBeenCalledTimes(2);
});
it("passes selected files to the page", () => {
  const onFiles = vi.fn();
  render(<FileUploader onFiles={onFiles} />);
  const file = new File(["test"], "test.txt");
  fireEvent.change(screen.getByLabelText("Đính kèm"), {
    target: { files: [file] },
  });
  expect(onFiles).toHaveBeenCalledWith([file]);
});
it("returns the selected style ID", () => {
  const onValueChange = vi.fn();
  render(
    <StylePicker
      value="a"
      onValueChange={onValueChange}
      options={[
        { id: "a", label: "A" },
        { id: "b", label: "B" },
      ]}
    />,
  );
  expect(screen.getByText("A").getAttribute("aria-pressed")).toBe("true");
  fireEvent.click(screen.getByText("B"));
  expect(onValueChange).toHaveBeenCalledWith("b");
});
it("closes a labelled modal on Escape", () => {
  render(
    <Modal title="Lưu" trigger={<Button>Mở</Button>}>
      Nội dung
    </Modal>,
  );
  fireEvent.click(screen.getByText("Mở"));
  fireEvent.keyDown(screen.getByRole("dialog", { name: "Lưu" }), {
    key: "Escape",
  });
  expect(screen.queryByRole("dialog")).toBeNull();
});
it("shows keyboard help and dismisses it", () => {
  render(
    <Tooltip text="Tip">
      <Button>Help</Button>
    </Tooltip>,
  );
  const button = screen.getByRole("button");
  fireEvent.focus(button);
  expect(screen.getByRole("tooltip").id).toBe(
    button.getAttribute("aria-describedby"),
  );
  fireEvent.keyDown(button, { key: "Escape" });
  expect(screen.queryByRole("tooltip")).toBeNull();
});
it("mounts just one narrow preview on demand", () => {
  vi.stubGlobal("matchMedia", () => ({
    matches: true,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  }));
  render(<ProposalLayout content="A" preview="B" design="C" />);
  expect(screen.queryByText("B")).toBeNull();
  fireEvent.click(screen.getByText("Xem trước"));
  expect(screen.getAllByText("B")).toHaveLength(1);
});
