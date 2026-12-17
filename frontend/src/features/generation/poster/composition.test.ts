import { describe, expect, it, vi } from "vitest";
import type { DocumentSpec } from "@/features/editor/types";
import { composeHTML, readComposition } from "./composition";
import { buildPosterSpec } from "./layout";
import { examples, inputFromSpec } from "./model";

const base: DocumentSpec = {
  schemaVersion: 1, documentId: "document", revision: 7,
  canvas: { width: 1080, height: 1350, backgroundColor: "#FFFFFF" },
  theme: { fontFamily: "Arial", primaryColor: "#000000" }, elements: [],
};
const block = {
  x: 10, y: 120, width: 500, padding: 10, gap: 8, headingSize: 42, bodySize: 28,
  align: "left", flow: "stack", ink: "#112233", paper: "#FFFFFF", opacity: 0.9, radius: 16,
};
const plan = {
  font: "Georgia", accent: "#80441D",
  title: { ...block, y: 10, headingSize: 100 },
  sections: [block, { ...block, x: 560, flow: "inline" }],
};

// jsdom has no layout engine. Simulate a title whose height changes with
// type size and two fixed cards side-by-side to exercise collision handling.
function mockGeometry() {
  vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockImplementation(function (this: HTMLElement) {
    if (this.style.display === "grid") {
      const heading = this.querySelector<HTMLElement>(":scope > div > div")!;
      const height = this.children.length === 1 ? parseFloat(heading.style.lineHeight) + 20 : 220;
      return new DOMRect(0, 0, 500, height);
    }
    return new DOMRect(10, 10, 200, parseFloat(this.style.minHeight) || 20);
  });
}

describe("AI poster composition", () => {
  it("uses a closed design vocabulary and drops extraneous markup", () => {
    expect(readComposition({ ...plan, css: "@import 'evil'", title: { ...plan.title, html: "<script>" } })).toEqual(plan);
    for (const field of [
      { font: "url(x)" }, { accent: "red" }, { sections: [block] },
      { title: null }, { title: { ...block, opacity: NaN } },
    ]) expect(() => readComposition({ ...plan, ...field })).toThrow("invalid_composition");
  });

  it.each([
    { width: 239 }, { x: 581 }, { y: 1300 }, { gap: 0.5 }, { headingSize: 99 }, { bodySize: 12 },
    { align: "justify" }, { flow: "flex" }, { paper: "#ffffff;display:none" }, { opacity: "0.5" },
  ])("disallows invalid section settings %o", fields => {
    expect(() => readComposition({ ...plan, sections: [block, { ...block, ...fields }] })).toThrow("invalid_composition");
  });

  it.each(["sequence", "comparison", "grid", "editorial"] as const)("keeps the original %s copy editable", structure => {
    mockGeometry();
    const spec = buildPosterSpec(base, { ...examples.comparison, structure }, "asset");
    const result = composeHTML(spec, readComposition(plan));
    expect(result.theme).toEqual({ fontFamily: plan.font, primaryColor: plan.accent });
    expect(result.elements[0]).toBe(spec.elements[0]);
    expect(inputFromSpec(result, "")).toEqual(inputFromSpec(spec, ""));
    expect(result.elements.filter(e => e.kind === "text").map(e => e.id))
      .toEqual(spec.elements.filter(e => e.kind === "text").map(e => e.id));
    const title = result.elements.find(e => e.kind === "text" && e.id === "poster-title");
    expect(title).toMatchObject({ style: { fontSize: 70, color: block.ink }, frame: { x: 20, y: 20 } });
  });

  it("rejects impossible overlaps and removes the hidden layout host", () => {
    mockGeometry();
    const count = document.body.childElementCount;
    const spec = buildPosterSpec(base, examples.comparison, "asset");
    const composition = readComposition({ ...plan, sections: [block, { ...block, y: 140 }] });
    expect(() => composeHTML(spec, composition)).toThrow("text_overflow");
    expect(document.body.childElementCount).toBe(count);
  });
});

it("shifts a whole card off detailed artwork and leaves a quiet background alone", async () => {
  const { avoidArtwork } = await import("./placement");
  mockGeometry();
  const spec = composeHTML(buildPosterSpec(base, examples.comparison, "asset"), readComposition(plan));
  const data = new Uint8ClampedArray(540 * 675 * 4);
  const image = { width: 540, height: 675, data } as ImageData;
  expect(avoidArtwork(spec, examples.comparison, image)).toEqual(spec);
  for (let y = 62; y < 168; y++) {
    for (let x = 6; x < 254; x += 2) data[(y * 540 + x) * 4] = 250;
  }
  const result = avoidArtwork(spec, examples.comparison, image);
  const movement = (id: string) => result.elements.find(el => el.id === id)!.frame.y -
    spec.elements.find(el => el.id === id)!.frame.y;
  expect(movement("poster-paper-1")).toBeGreaterThan(500);
  expect(movement("poster-heading-1")).toBe(movement("poster-paper-1"));
  expect(movement("poster-body-1")).toBe(movement("poster-paper-1"));
  expect(movement("poster-paper-2")).toBe(0);
});
