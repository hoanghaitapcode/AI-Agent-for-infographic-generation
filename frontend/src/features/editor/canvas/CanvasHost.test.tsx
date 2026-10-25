import { StrictMode, createRef } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { renderWithI18n as render } from "@/i18n/testing";
import { fixture } from "../tests/fixture";
import { CanvasHost } from "./CanvasHost";
import type { CanvasHostRef } from "./types";
import type { DocumentSpec, TextElement } from "../types";

function deepFreeze<T>(obj: T): T {
  if (obj !== null && typeof obj === "object") {
    Object.values(obj).forEach(deepFreeze);
    Object.freeze(obj);
  }
  return obj;
}

afterEach(cleanup);

describe("CanvasHost", () => {
  it.each(["readOnly", "contentLock", "restoredSpec"] as const)("R11-T04/T05: %s discards the open buffer without erasing accepted text", (transition) => {
    const spec = fixture();
    if (spec.elements[0].kind !== "text") throw new Error("Text fixture required");
    spec.elements[0].text = "Already accepted draft";
    const onChange = vi.fn();
    const { rerender } = render(<CanvasHost spec={spec} onChange={onChange} />);
    fireEvent.doubleClick(screen.getByTestId("text-layer-title-01"));
    fireEvent.change(screen.getByTestId("textarea-title-01"), { target: { value: "Unaccepted buffer" } });
    const next = transition === "readOnly" ? spec : structuredClone(spec);
    if (transition === "contentLock") next.elements[0].locks.content = true;
    if (transition === "restoredSpec") next.revision = 2;
    rerender(<CanvasHost spec={next} readOnly={transition === "readOnly"} onChange={onChange} />);
    expect(screen.queryByTestId("textarea-title-01")).toBeNull();
    expect(screen.getByTestId("text-layer-title-01").textContent).toBe("Already accepted draft");
    expect(onChange).not.toHaveBeenCalled();
    rerender(<CanvasHost spec={next} onChange={onChange} />);
    fireEvent.doubleClick(screen.getByTestId("text-layer-title-01"));
    if (transition === "contentLock") expect(screen.queryByTestId("textarea-title-01")).toBeNull();
    else expect(screen.getByTestId("textarea-title-01")).toHaveProperty("value", "Already accepted draft");
  });

  it("R11-T04: position/size/content locks remain visible and content-locked text cannot edit", () => {
    const spec = fixture();
    spec.elements[0].locks = { position: true, size: true, content: true };
    const onChange = vi.fn();
    render(<CanvasHost spec={spec} selectedId="title-01" onChange={onChange} />);
    expect(screen.getByText(/Vị trí · Kích thước · Nội dung/)).toBeTruthy();
    fireEvent.doubleClick(screen.getByTestId("text-layer-title-01"));
    expect(screen.queryByTestId("textarea-title-01")).toBeNull();
    expect(onChange).not.toHaveBeenCalled();
  });
  it("R11-T02: changing documents clears selection even if the next document reuses the element ID", () => {
    const onSelectionChange = vi.fn();
    const { rerender } = render(<CanvasHost spec={fixture()} onSelectionChange={onSelectionChange} />);
    fireEvent.click(screen.getByTestId("text-layer-title-01"));
    expect(screen.getByTestId("selection-overlay")).toBeTruthy();
    rerender(<CanvasHost spec={{ ...fixture(), documentId: "99999999-9999-4999-8999-999999999999" }} onSelectionChange={onSelectionChange} />);
    expect(screen.queryByTestId("selection-overlay")).toBeNull();
    expect(onSelectionChange).toHaveBeenLastCalledWith(null);
  });
  it("R11-T08: an unavailable asset keeps its frame and a useful fallback without changing the document", () => {
    const spec = fixture();
    const image = spec.elements.find(element => element.kind === "image")!;
    if (image.kind !== "image") throw new Error("Image fixture required");
    image.assetId = "55555555-5555-4555-8555-555555555555";
    const onChange = vi.fn();
    const { container } = render(<CanvasHost spec={spec} onChange={onChange} />);
    fireEvent.error(container.querySelector("image")!);
    expect(screen.getByTestId("image-placeholder-illustration-01")).toBeTruthy();
    expect(screen.getByText("Không tải được ảnh")).toBeTruthy();
    expect(onChange).not.toHaveBeenCalled();
  });
  it("R11-T05: a document change discards only the open text buffer, even when element ID and text match", () => {
    const first = fixture();
    const onChange = vi.fn();
    const { rerender } = render(<CanvasHost spec={first} onChange={onChange} />);
    fireEvent.doubleClick(screen.getByTestId("text-layer-title-01"));
    fireEvent.change(screen.getByTestId("textarea-title-01"), { target: { value: "Old scope buffer" } });
    const second = { ...fixture(), documentId: "99999999-9999-4999-8999-999999999999" };
    rerender(<CanvasHost spec={second} onChange={onChange} />);
    expect(screen.queryByTestId("textarea-title-01")).toBeNull();
    fireEvent.doubleClick(screen.getByTestId("text-layer-title-01"));
    expect(screen.getByTestId("textarea-title-01")).toHaveProperty("value", "Quy trình thực hiện đồ án");
    expect(onChange).not.toHaveBeenCalled();
  });
  it("R11-T03: only the owner accepts a text edit; an unchanged prop remains authoritative", () => {
    const spec = fixture();
    const onChange = vi.fn();
    render(<CanvasHost spec={spec} onChange={onChange} />);
    fireEvent.doubleClick(screen.getByTestId("text-layer-title-01"));
    fireEvent.change(screen.getByTestId("textarea-title-01"), { target: { value: "Candidate not accepted" } });
    fireEvent.blur(screen.getByTestId("textarea-title-01"));
    expect(onChange).toHaveBeenCalledTimes(1);
    expect(screen.getByTestId("text-layer-title-01").textContent).toBe("Quy trình thực hiện đồ án");
  });
  it("AC1: renders Vietnamese text, rectangle shape, and image placeholder from standard fixture", () => {
    const spec = fixture();
    render(<CanvasHost spec={spec} />);

    // 1. Vietnamese text rendering
    expect(screen.getByText("Quy trình thực hiện đồ án")).toBeTruthy();

    // 2. Rectangle shape element
    const shape = document.querySelector('[data-element-id="panel-01"] rect');
    expect(shape).not.toBeNull();
    expect(shape?.getAttribute("fill")).toBe("#E8F3F0");
    expect(shape?.getAttribute("stroke")).toBe("#126B5E");
    expect(shape?.getAttribute("rx")).toBe("24");

    // 3. Image placeholder element (assetId === null)
    expect(screen.getByTestId("image-placeholder-illustration-01")).toBeTruthy();
    expect(screen.getByText("Minh họa quy trình thực hiện đồ án")).toBeTruthy();
  });

  it("AC2: editing a text element emits new DocumentSpec via onChange, preserving documentId, revision, and other elements", () => {
    const original = fixture();
    const handleChange = vi.fn();
    const handleSelect = vi.fn();

    render(
      <CanvasHost
        spec={original}
        onChange={handleChange}
        onSelectionChange={handleSelect}
      />
    );

    // Double-click on text layer to start editing
    const textLayer = screen.getByTestId("text-layer-title-01");
    fireEvent.doubleClick(textLayer);

    // Textarea appears
    const textarea = screen.getByTestId("textarea-title-01") as HTMLTextAreaElement;
    expect(textarea).toBeTruthy();
    expect(textarea.value).toBe("Quy trình thực hiện đồ án");

    // Change text
    fireEvent.change(textarea, {
      target: { value: "Quy trình thực hiện đồ án (Đã chỉnh sửa tiếng Việt)" },
    });
    fireEvent.blur(textarea);

    expect(handleChange).toHaveBeenCalledTimes(1);
    const updatedSpec: DocumentSpec = handleChange.mock.calls[0][0];

    // Preserves document metadata
    expect(updatedSpec.documentId).toBe(original.documentId);
    expect(updatedSpec.revision).toBe(original.revision);
    expect(updatedSpec.schemaVersion).toBe(1);

    // Updated text element
    const updatedTitle = updatedSpec.elements.find((el) => el.id === "title-01") as TextElement;
    expect(updatedTitle.text).toBe("Quy trình thực hiện đồ án (Đã chỉnh sửa tiếng Việt)");

    // Other elements remain intact and preserved in order
    expect(updatedSpec.elements[1]).toEqual(original.elements[1]);
    expect(updatedSpec.elements[2]).toEqual(original.elements[2]);
  });

  it("AC3: readOnly=true prevents editing and does not mutate deeply frozen persistence DocumentSpec", () => {
    const frozenSpec = deepFreeze(fixture());
    const handleChange = vi.fn();
    const handleSelect = vi.fn();

    render(
      <CanvasHost
        spec={frozenSpec}
        readOnly={true}
        onChange={handleChange}
        onSelectionChange={handleSelect}
      />
    );

    // Text is rendered
    expect(screen.getByText("Quy trình thực hiện đồ án")).toBeTruthy();

    // Attempting double-click in readOnly mode should NOT open textarea
    const textLayer = screen.getByTestId("text-layer-title-01");
    fireEvent.doubleClick(textLayer);
    expect(screen.queryByTestId("textarea-title-01")).toBeNull();

    // Selecting element should work
    fireEvent.click(textLayer);
    expect(handleSelect).toHaveBeenCalledWith("title-01");

    // Original remains frozen and unmodified
    expect(Object.isFrozen(frozenSpec)).toBe(true);
    expect(handleChange).not.toHaveBeenCalled();
  });

  it("AC4: mounting, unmounting, and remounting cleans up event listeners without duplicate canvases or memory leaks", () => {
    const addSpy = vi.spyOn(window, "addEventListener");
    const removeSpy = vi.spyOn(window, "removeEventListener");

    const { unmount } = render(
      <StrictMode>
        <CanvasHost spec={fixture()} />
      </StrictMode>
    );

    const initialSvgCount = document.querySelectorAll('[data-testid="canvas-host-svg"]').length;
    expect(initialSvgCount).toBe(1);

    // Unmount
    unmount();

    // Verify keydown listener was cleaned up
    expect(removeSpy).toHaveBeenCalledWith("keydown", expect.any(Function));

    // Remount
    render(<CanvasHost spec={fixture()} />);
    const remountSvgCount = document.querySelectorAll('[data-testid="canvas-host-svg"]').length;
    expect(remountSvgCount).toBe(1);

    addSpy.mockRestore();
    removeSpy.mockRestore();
  });

  it("AC5: exposes read/export helpers and selection without a second document owner", async () => {
    const hostRef = createRef<CanvasHostRef>();
    const original = fixture();

    const { rerender } = render(<CanvasHost ref={hostRef} spec={original} />);

    expect(hostRef.current).not.toBeNull();

    // getSpec
    expect(hostRef.current?.getSpec().documentId).toBe(original.documentId);

    // getSelection & setSelection
    expect(hostRef.current?.getSelection()).toBeNull();
    hostRef.current?.setSelection("panel-01");
    expect(hostRef.current?.getSelection()).toBe("panel-01");

    // Selection overlay is displayed with lock badge after state render
    await waitFor(() => {
      expect(screen.getByTestId("selection-overlay")).toBeTruthy();
    });
    expect(screen.getByText(/Nội dung/)).toBeTruthy(); // panel-01 has locks.content = true

    // The owner supplies the next document, never an imperative load.
    const newSpec: DocumentSpec = {
      ...original,
      documentId: "99999999-9999-9999-9999-999999999999",
      revision: 3,
    };
    rerender(<CanvasHost ref={hostRef} spec={newSpec} />);
    expect(hostRef.current?.getSpec().documentId).toBe("99999999-9999-9999-9999-999999999999");
  });

  it("handles selection and deselection via background click and Escape key", () => {
    const handleSelect = vi.fn();
    render(<CanvasHost spec={fixture()} onSelectionChange={handleSelect} />);

    // Select text layer
    fireEvent.click(screen.getByTestId("text-layer-title-01"));
    expect(handleSelect).toHaveBeenCalledWith("title-01");

    // Deselect via Escape key
    fireEvent.keyDown(window, { key: "Escape" });
    expect(handleSelect).toHaveBeenCalledWith(null);

    // Select panel
    fireEvent.click(document.querySelector('[data-element-id="panel-01"]')!);
    expect(handleSelect).toHaveBeenCalledWith("panel-01");

    // Deselect via click background
    fireEvent.click(document.querySelector('[data-canvas-bg="true"]')!);
    expect(handleSelect).toHaveBeenCalledWith(null);
  });
});
