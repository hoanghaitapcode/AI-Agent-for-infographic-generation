import { cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { renderWithI18n as render } from "@/i18n/testing";
import { DesignPreview } from "./DesignPreview";
import { DesignCards } from "./DesignCards";
import { listPreviousDesigns } from "./previousDesignsApi";

vi.mock("./previousDesignsApi", () => ({ listPreviousDesigns: vi.fn() }));

afterEach(cleanup);

const layouts = [
  { id: "bento-grid", vi: "Lưới thẻ", en: "Bento grid", instruction: "" },
  { id: "linear-progression", vi: "Tuần tự", en: "Linear", instruction: "",
    variants: [{ id: "timeline", vi: "Dòng thời gian", en: "Timeline", instruction: "" }] },
];
const styles = [
  { id: "craft-handmade", vi: "Cắt giấy", en: "Paper", group: 1, recommendedLayout: "bento-grid" },
  { id: "chalkboard", vi: "Bảng phấn", en: "Chalkboard", group: 2, recommendedLayout: "linear-progression" },
];
const value = { layoutId: "bento-grid", styleId: "craft-handmade", prompt: "private prompt" };

function svgFrom(image: HTMLElement) {
  const source = image.getAttribute("src")!;
  expect(source).toMatch(/^data:image\/svg\+xml/);
  return decodeURIComponent(source);
}

it("renders the selected pair, previews ratios, and browses a different layout variant", () => {
  const onChange = vi.fn();
  render(<DesignPreview {...{ layouts, styles, value, onChange }} />);
  const sample = screen.getByRole("img", { name: /Thời đại AI · Lưới thẻ · Cắt giấy/ });
  expect(svgFrom(sample)).not.toContain(value.prompt);
  fireEvent.change(screen.getByLabelText("Tỉ lệ mẫu"), { target: { value: "16:9" } });
  expect(svgFrom(sample)).toContain('viewBox="0 0 960 540"');
  fireEvent.click(screen.getByRole("button", { name: "Duyệt bố cục và phong cách" }));
  fireEvent.change(screen.getByLabelText("Bố cục xem mẫu"), { target: { value: "linear-progression:timeline" } });
  const choice = screen.getByRole("button", { name: /Tuần tự · Dòng thời gian · Bảng phấn/ });
  expect(svgFrom(choice.querySelector("img")!)).toContain("Phép thử Turing");
  fireEvent.click(choice);
  expect(onChange).toHaveBeenCalledWith({ layoutId: "linear-progression", variantId: "timeline", styleId: "chalkboard" });
});

it("uses each suggestion's actual SVG and applies the pair without editing the prompt", () => {
  const onChange = vi.fn();
  const variant = layouts[1].variants![0];
  render(<DesignCards review={{ source: "server", designs: [
    { layout: layouts[0], style: styles[1], reason: "Cards" },
    { layout: layouts[1], variant, style: styles[1], reason: "Milestones" },
  ] }} draft={value} disabled={false} onChange={onChange} />);
  const buttons = screen.getAllByRole("button");
  expect(svgFrom(buttons[0].querySelector("img")!)).not.toBe(svgFrom(buttons[1].querySelector("img")!));
  fireEvent.click(buttons[1]);
  expect(onChange).toHaveBeenCalledWith({ prompt: value.prompt, layoutId: "linear-progression", variantId: "timeline", styleId: "chalkboard" });
});

it("loads historical images only when requested and reuses a stored selection", async () => {
  const first = {
    id: "1", projectName: "Dự án cũ", assetUrl: "/api/v1/assets/image",
    layoutId: "linear-progression", variantId: "timeline", styleId: "chalkboard",
  };
  const request = vi.mocked(listPreviousDesigns).mockReset()
    .mockResolvedValueOnce({ items: [first], nextBefore: "next" })
    .mockResolvedValueOnce({ items: [{ ...first, id: "2", projectName: "Mẫu tự do", layoutId: "" }], nextBefore: null });
  const onChange = vi.fn();
  render(<DesignPreview {...{ layouts, styles, value, onChange }} accountScope="test-account" />);
  expect(request).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("tab", { name: "Các mẫu cũ" }));
  const image = await screen.findByRole("button", { name: /Tuần tự · Dòng thời gian · Bảng phấn · Dự án cũ/ });
  expect(image.querySelector("img")?.getAttribute("src")).toBe(first.assetUrl);
  fireEvent.click(screen.getByRole("button", { name: "Xem thêm" }));
  const legacy = await screen.findByRole("button", { name: /Chưa lưu bố cục.*Mẫu tự do/ });
  expect((legacy as HTMLButtonElement).disabled).toBe(true);
  expect(request).toHaveBeenLastCalledWith("next", expect.any(AbortSignal));
  fireEvent.click(image);
  expect(onChange).toHaveBeenCalledWith({ layoutId: "linear-progression", variantId: "timeline", styleId: "chalkboard" });
  expect(screen.getByRole("tab", { name: "Mẫu SVG" }).getAttribute("aria-selected")).toBe("true");
});
