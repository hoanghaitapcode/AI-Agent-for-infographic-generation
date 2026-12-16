import { describe, expect, it } from "vitest";
import { readDesignReview } from "./designSuggestions";

const analysisId = "10101010-2222-3333-4444-000000000001";
const process = { id: "process", vi: "Các bước", en: "Steps", instruction: "Steps" };
const layouts = [
  { id: "linear-progression", vi: "Tuần tự", en: "Linear", instruction: "Line", variants: [process] },
  { id: "bento-grid", vi: "Lưới", en: "Grid", instruction: "Cards" },
];
const styles = [
  { id: "chalkboard", vi: "Bảng phấn", en: "Chalkboard", group: 2, recommendedLayout: "linear-progression" },
  { id: "origami", vi: "Gấp giấy", en: "Origami", group: 1, recommendedLayout: "bento-grid" },
];
const steps = { layoutId: "linear-progression", variantId: "process", styleId: "chalkboard", reason: "Show each step." };
const cards = { layoutId: "bento-grid", variantId: null, styleId: "origami", reason: "Compare cards." };
const recommendations = [steps, cards, { ...steps, styleId: "origami" }];

describe("design recommendations", () => {
  it("resolves IDs against the catalog, allowing a different style on the same layout", () => {
    const review = readDesignReview({ analysisId, recommendations }, layouts, styles);
    expect(review.analysisId).toBe(analysisId);
    expect(review.designs[0]).toEqual({ layout: layouts[0], variant: process, style: styles[0], reason: steps.reason });
    expect(review.designs[1]?.variant).toBeUndefined();
    expect(review.designs[2]?.style).toEqual(styles[1]);
  });

  it.each(["", undefined])("accepts designs without an analysis ID (%s)", id => {
    const review = readDesignReview({ analysisId: id, recommendations }, layouts, styles);
    expect(review.analysisId).toBeUndefined();
    expect(review.source).toBe("server");
    expect(review.designs).toHaveLength(3);
  });

  it.each([
    { analysisId: "not-a-uuid", recommendations },
    { fallback: "true", recommendations },
    { recommendations: [steps, cards] },
    { recommendations: [steps, cards, steps] },
    { recommendations: [steps, cards, { ...cards, variantId: "process" }] },
    { recommendations: [steps, cards, { ...steps, styleId: "../untrusted" }] },
    { recommendations: [steps, cards, { ...steps, layoutId: "unknown" }] },
    { recommendations: [steps, cards, { ...cards, styleId: "chalkboard", reason: " " }] },
  ])("rejects malformed or unmapped designs as a unit: %#", value => {
    expect(() => readDesignReview(value, layouts, styles)).toThrow(TypeError);
  });
});
