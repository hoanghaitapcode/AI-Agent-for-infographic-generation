import { cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { renderWithI18n as render } from "@/i18n/testing";
import { DesignPreview } from "./DesignPreview";

afterEach(cleanup);

const layouts = [{ id: "bento-grid" }, { id: "hub-spoke" }, { id: "linear-progression", variants: [{ id: "process" }] }];
const styles = [{ id: "craft-handmade" }, { id: "technical-schematic" }, { id: "chalkboard" }];
const value = { layoutId: "bento-grid", styleId: "craft-handmade", prompt: "private prompt" };

it("compares nine local water-cycle samples at every preview ratio without changing the design", () => {
  const onChange = vi.fn();
  render(<DesignPreview {...{ layouts, styles, value, onChange }} />);
  fireEvent.click(screen.getByRole("button", { name: /So sánh 9 mẫu/ }));
  for (const [ratio, dimensions] of Object.entries({
    "1:1": "900 900", "4:5": "900 1125", "9:16": "900 1600", "16:9": "1200 675",
  })) {
    fireEvent.change(screen.getByLabelText("Tỉ lệ mẫu"), { target: { value: ratio } });
    const samples = screen.getAllByRole("img").map(img => decodeURIComponent(img.getAttribute("src")!));
    expect(new Set(samples).size).toBe(9);
    for (const sample of samples) {
      expect(sample).toMatch(/^data:image\/svg\+xml/);
      expect(sample).toMatch(/Vòng tuần hoàn nước/i);
      expect(sample).toContain('viewBox="0 0 ' + dimensions + '"');
      expect(sample).not.toContain(value.prompt);
      expect(sample).not.toMatch(/NaN|undefined/);
    }
  }
  expect(onChange).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: /Process.*Chalkboard/ }));
  expect(onChange).toHaveBeenCalledWith({ layoutId: "linear-progression", variantId: "process", styleId: "chalkboard" });
});

it("keeps a Timeline preset visible without presenting Process artwork or offering unavailable variants", () => {
  render(<DesignPreview layouts={[{ id: "linear-progression", vi: "Tuần tự", variants: [{ id: "timeline", vi: "Dòng thời gian" }] }]}
    styles={[{ id: "chalkboard", vi: "Bảng phấn" }]} onChange={vi.fn()}
    value={{ layoutId: "linear-progression", variantId: "timeline", styleId: "chalkboard" }} />);
  expect(screen.getByText(/Tuần tự · Dòng thời gian · Bảng phấn/)).toBeTruthy();
  expect(screen.getByText(/Chưa có mẫu SVG/)).toBeTruthy();
  expect(screen.queryByRole("img")).toBeNull();
  expect(screen.queryByRole("button")).toBeNull();
});
