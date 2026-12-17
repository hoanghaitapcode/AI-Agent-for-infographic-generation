import { expect, it } from "vitest";
import { standardDocumentFixture as base } from "@/features/editor/fixtures/standardFixture";
import { buildBackgroundPrompt, buildPosterSpec, POSTER_PROMPT_HEADER } from "./layout";
import { examples, inputFromSpec, isPoster, recoverPlan, withBackground } from "./model";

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
  for (const patch of [{ sections: [] }, { title: "ạ".repeat(81) }, { tone: "invalid" }, { structure: "comparison" }]) {
    expect(recoverPlan(POSTER_PROMPT_HEADER + JSON.stringify({ ...examples.sequence, ...patch }))).toBeUndefined();
  }
});
