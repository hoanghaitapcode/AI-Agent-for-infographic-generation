import { createTranslator } from "next-intl";
import { describe, expect, it } from "vitest";
import viMessages from "../../messages/vi.json";
import enMessages from "../../messages/en.json";
import { isLocale } from "./config";

function flatten(value: Record<string, unknown>, prefix = ""): Record<string, string> {
  return Object.fromEntries(Object.entries(value).flatMap(([key, entry]) => {
    const path = prefix ? `${prefix}.${key}` : key;
    return typeof entry === "string" ? [[path, entry]] : Object.entries(flatten(entry as Record<string, unknown>, path));
  }));
}

describe("translation catalogs", () => {
  it("has a nonempty translation for every key in both languages", () => {
    const vi = flatten(viMessages);
    const en = flatten(enMessages);
    expect(Object.keys(en).sort()).toEqual(Object.keys(vi).sort());
    for (const key of Object.keys(vi)) {
      expect(en[key].trim(), key).not.toBe("");
      expect(vi[key].trim(), key).not.toBe("");
      expect(en[key].match(/\{\w+\}/g)?.sort() ?? [], key).toEqual(vi[key].match(/\{\w+\}/g)?.sort() ?? []);
    }
  });
  it("formats translated dynamic UI messages", () => {
    const t = createTranslator({ locale: "en", messages: enMessages });
    expect(t("auth.showPassword", { label: "password" })).toBe("Show password");
    expect(t("editor.saved", { revision: 12 })).toBe("Saved · version 12");
  });
  it.each([
    ["en", enMessages, "1 layer", "2 layers", "1 example", "2 examples"],
    ["vi", viMessages, "1 lớp", "2 lớp", "1 mẫu", "2 mẫu"],
  ] as const)("formats layer and example counts in %s", (locale, messages, oneLayer, layers, oneExample, examples) => {
    const t = createTranslator({ locale, messages });
    expect(t("versionHistory.preview.meta.layers", { count: 1 })).toBe(oneLayer);
    expect(t("versionHistory.preview.meta.layers", { count: 2 })).toBe(layers);
    expect(t("landing.redesign.gallery.catalogCount", { count: 1 })).toBe(oneExample);
    expect(t("landing.redesign.gallery.catalogCount", { count: 2 })).toBe(examples);
  });
  it("rejects unsupported or malformed locales", () => {
    expect(isLocale("vi")).toBe(true);
    expect(isLocale("en")).toBe(true);
    for (const value of ["../en", "en-US", "fr", undefined, ""]) expect(isLocale(value)).toBe(false);
  });
});
