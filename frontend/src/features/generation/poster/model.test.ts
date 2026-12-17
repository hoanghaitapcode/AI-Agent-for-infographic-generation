import { expect, it } from "vitest";
import { standardDocumentFixture as base } from "@/features/editor/fixtures/standardFixture";
import { buildBackgroundPrompt, buildPosterSpec, fitLayout, POSTER_PROMPT_HEADER } from "./layout";
import { examples, inputFromSpec, isPoster, plannedPoster, recoverPlan, withBackground } from "./model";

it.each(Object.values(examples))("restores $structure copy, structure and tone independently of asset and renderer", plan => {
  const spec = buildPosterSpec(base, plan, "first");
  expect(isPoster(base)).toBe(false);
  expect(isPoster(spec)).toBe(true);
  const changed = withBackground(spec, "next");
  expect(changed.elements[0]).toMatchObject({ assetId: "next" });
  expect(changed.elements.slice(1)).toEqual(spec.elements.slice(1));
  expect(inputFromSpec(changed, plan.style)).toEqual(plan);
  expect(recoverPlan(buildBackgroundPrompt(plan))).toEqual(plan);
});

it("does not recover ordinary prompts, malformed plans or oversized copy", () => {
  expect(recoverPlan("A city in the rain")).toBeUndefined();
  expect(recoverPlan(POSTER_PROMPT_HEADER + "{")).toBeUndefined();
  for (const patch of [{ palette: "missing" }, { visualStyle: "__proto__" }, { variantId: "timeline" }, { sections: [] }, { title: "ạ".repeat(81) }, { tone: "invalid" }, { structure: "comparison" }]) {
    expect(recoverPlan(POSTER_PROMPT_HEADER + JSON.stringify({ ...examples.sequence, ...patch }))).toBeUndefined();
  }
});

it.each([2, 3, 4])("fits %i bento cards and recovers their palette, content and grid", count => {
  const sections = [...examples.sequence.sections, examples.comparison.sections[0]].slice(0, count);
  const input = fitLayout({ ...examples.sequence, sections, layoutId: "bento-grid", palette: "warm", visualStyle: "editorial" });
  expect(input.structure).toBe("grid");
  const spec = buildPosterSpec(base, input, "garden");
  expect(spec.theme).toEqual({ fontFamily: "Georgia", primaryColor: "#c78950" });
  expect(inputFromSpec(spec, input.style)).toMatchObject({ structure: "grid", palette: "warm", sections });
  expect(recoverPlan(buildBackgroundPrompt(input))).toEqual(input);
  const cards = spec.elements.filter(el => el.id.startsWith("poster-card-")).map(el => el.frame);
  expect(cards).toHaveLength(count);
  for (const [index, card] of cards.entries()) {
    expect(card.x + card.width).toBeLessThanOrEqual(spec.canvas.width);
    expect(card.y + card.height).toBeLessThanOrEqual(spec.canvas.height);
    for (const other of cards.slice(index + 1)) {
      expect(card.x + card.width <= other.x || card.y + card.height <= other.y).toBe(true);
    }
  }
});

it("does not truncate copy when switching to a two-sided layout", () => {
  const draft = fitLayout({ ...examples.sequence, layoutId: "binary-comparison", variantId: "before-after" });
  expect(draft.sections).toEqual(examples.sequence.sections);
  expect(fitLayout({ ...draft, sections: draft.sections.slice(0, 2) }).structure).toBe("comparison");
  expect(fitLayout({ ...draft, layoutId: "dense-modules", variantId: "free-flowing" }).structure).toBe("editorial");
});

it("removes consecutive planner labels only for numbered step frames", () => {
  const plan = { ...examples.sequence, sections: examples.sequence.sections.map((section, i) =>
    ({ ...section, heading: (i + 1) + ". " + section.heading })) };
  expect(plannedPoster(plan, { layoutId: "linear-progression" }).sections).toEqual(examples.sequence.sections);
  expect(plannedPoster(plan, { layoutId: "bento-grid" }).sections).toEqual(plan.sections);
  plan.sections[1].heading = "2.5 kg giấy";
  expect(plannedPoster(plan, {}).sections).toEqual(plan.sections);
});
