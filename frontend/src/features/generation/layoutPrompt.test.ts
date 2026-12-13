import { expect, it } from "vitest";
import { readImageDraft } from "./layoutPrompt";
import { limitPrompt, promptLength } from "@/lib/constants/generation";

it("restores old drafts without putting instructions into new drafts", () => {
  const prompt = "Tiêu đề\n\nDòng thứ hai";
  const old = prompt + "\n\n[Layout: linear-progression] [Variant: process] Đánh số.";
  const selection = { layoutId: "linear-progression", variantId: "process" };
  expect(readImageDraft({ prompt: old })).toEqual({ prompt, ...selection });
  expect(readImageDraft({ prompt: old + "\nNội dung khác" }).prompt).toBe(old + "\nNội dung khác");
  expect(readImageDraft({ prompt, ...selection })).toEqual({ prompt, ...selection });
});

it("counts Unicode code points without splitting an emoji", () => {
  const full = "ạ".repeat(9999) + "🌱";
  expect(promptLength(full)).toBe(10000);
  expect(limitPrompt(full + "x")).toBe(full);
});
