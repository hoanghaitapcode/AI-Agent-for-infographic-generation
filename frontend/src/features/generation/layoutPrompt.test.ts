import { expect, it } from "vitest";
import { readImageDraft } from "./layoutPrompt";
import { limitPrompt, promptLength } from "@/lib/constants/generation";

it("restores old drafts without putting instructions into new drafts", () => {
  const prompt = "Tiêu đề\n\nDòng thứ hai";
  const old = prompt + "\n\n[Layout: linear-progression] [Variant: process] Đánh số các bước, nối theo thứ tự bằng mũi tên, mỗi bước có biểu tượng hành động.";
  const selection = { layoutId: "linear-progression", variantId: "process" };
  expect(readImageDraft({ prompt: old })).toEqual({ prompt, ...selection });
  expect(readImageDraft({ prompt: old + "\nNội dung khác" }).prompt).toBe(old + "\nNội dung khác");
  expect(readImageDraft({ prompt, ...selection })).toEqual({ prompt, ...selection });
});

it("recognizes an exact legacy layout without a variant", () => {
  const prompt = "Draft\n\n[Layout: bento-grid] Chia nội dung thành các thẻ trên lưới, mỗi nhóm một thẻ, đọc từ trái sang phải rồi xuống dưới.";
  expect(readImageDraft({ prompt })).toEqual({ prompt: "Draft", layoutId: "bento-grid" });
  const structured = { prompt, layoutId: "linear-progression", variantId: "process" };
  expect(readImageDraft(structured)).toEqual(structured);
});

it.each([
  "[Layout: custom-map] Printed source label",
  "[Layout: bento-grid] Printed source label",
  "[Layout: bento-grid] Chia nội dung thành các thẻ trên lưới, mỗi nhóm một thẻ, đọc từ trái sang phải rồi xuống dưới. ",
  "[Layout: bento-grid] [Variant: process] Đánh số các bước, nối theo thứ tự bằng mũi tên, mỗi bước có biểu tượng hành động.",
  "[Layout: linear-progression] [Variant: custom] Đánh số các bước, nối theo thứ tự bằng mũi tên, mỗi bước có biểu tượng hành động.",
  "[Layout: linear-progression] [Variant: process] Đánh số.",
])("preserves authored or unrecognized text: %s", line => {
  const prompt = "Draft\n\n" + line;
  expect(readImageDraft({ prompt })).toStrictEqual({ prompt });
});

it("counts Unicode code points without splitting an emoji", () => {
  const full = "ạ".repeat(9999) + "🌱";
  expect(promptLength(full)).toBe(10000);
  expect(limitPrompt(full + "x")).toBe(full);
});
