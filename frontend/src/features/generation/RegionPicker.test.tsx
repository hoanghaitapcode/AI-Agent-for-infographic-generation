import { cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { renderWithI18n } from "@/i18n/testing";
import { RegionPicker } from "./RegionPicker";

afterEach(cleanup);

function setup(name: string) {
  const onChange = vi.fn();
  renderWithI18n(<RegionPicker url="/sample.png" disabled={false} onChange={onChange} />);
  fireEvent.click(screen.getByRole("button", { name }));
  const canvas = screen.getByRole("button", { name: "Ảnh gốc để khoanh vùng chỉnh sửa" });
  canvas.setPointerCapture = vi.fn();
  vi.spyOn(canvas, "getBoundingClientRect").mockReturnValue(new DOMRect(0, 0, 400, 200));
  fireEvent.pointerDown(canvas, { button: 0, pointerId: 1, clientX: 300, clientY: 150 });
  return { canvas, onChange };
}

it.each([["Tròn", "circle"], ["Vuông", "square"], ["Bầu dục", "ellipse"]])(
  "keeps %s geometry when dragging backwards on a wide image", (label, shape) => {
    const { canvas, onChange } = setup(label);
    fireEvent.pointerUp(canvas, { pointerId: 1, clientX: 100, clientY: 50 });
    expect(onChange).toHaveBeenCalledWith({ shape, left: shape === "ellipse" ? 2500 : 5000,
      right: 7500, top: 2500, bottom: 7500 });
  });

it("closes the freehand contour and clips to the image", () => {
  const { canvas, onChange } = setup("Vẽ tự do");
  fireEvent.pointerMove(canvas, { pointerId: 1, clientX: 100, clientY: 60 });
  fireEvent.pointerMove(canvas, { pointerId: 1, clientX: 200, clientY: -10 });
  expect(canvas.querySelector("path")?.getAttribute("d")).toMatch(/Z$/);
  fireEvent.pointerUp(canvas, { pointerId: 1, clientX: 450, clientY: 80 });
  expect(onChange).toHaveBeenCalledWith({ shape: "freehand", left: 2500, top: 0, right: 10000, bottom: 7500,
    points: [{ x: 7500, y: 7500 }, { x: 2500, y: 3000 }, { x: 5000, y: 0 }, { x: 10000, y: 4000 }] });
});
