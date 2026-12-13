import { expect, it } from "vitest";
import { layoutSuffix, splitLayout } from "./layoutPrompt";

it("round trips a saved layout without altering multiline copy", () => {
  const text = "Tiêu đề\n\nDòng thứ hai";
  const suffix = layoutSuffix({ id: "bento-grid", vi: "Lưới", en: "Grid", instruction: "Dùng lưới." });
  expect(splitLayout(text + suffix)).toEqual({ text, id: "bento-grid", suffix });
  expect(splitLayout(text + suffix + "\nNội dung khác").text).toBe(text + suffix + "\nNội dung khác");
  expect(splitLayout(suffix).text).toBe("");
});
