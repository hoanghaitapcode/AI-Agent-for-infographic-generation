import { StrictMode, createRef } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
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

  it("AC5: exposes imperative ref methods (load, getSpec, getSelection, setSelection, exportToCanvas)", async () => {
    const hostRef = createRef<CanvasHostRef>();
    const original = fixture();

    render(<CanvasHost ref={hostRef} spec={original} />);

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

    // load new spec
    const newSpec: DocumentSpec = {
      ...original,
      documentId: "99999999-9999-9999-9999-999999999999",
      revision: 3,
    };
    hostRef.current?.load(newSpec);
    expect(hostRef.current?.getSpec().documentId).toBe("99999999-9999-9999-9999-999999999999");
    expect(hostRef.current?.getSelection()).toBeNull(); // Selection reset after load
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
