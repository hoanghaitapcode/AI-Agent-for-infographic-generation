import { expect, it } from "vitest";
import { standardDocumentFixture } from "@/features/editor/fixtures/standardFixture";
import { editLayer } from "./layerCommands";
import { buildPosterSpec } from "./layout";
import { examples } from "./model";

const sample = buildPosterSpec(standardDocumentFixture, examples.sequence, "asset");

it("adds unlocked custom text above all layers, with localized defaults and unique IDs", () => {
  const first = editLayer(sample, "", "add", true);
  const second = editLayer(first.spec, first.selectedId, "add", false);
  expect(first.selectedId).toMatch(/^poster-custom-/);
  expect(first.spec.elements.at(-1)).toMatchObject({ id: first.selectedId, text: "Văn bản mới" });
  expect(second.selectedId).not.toBe(first.selectedId);
  expect(second.spec.elements.at(-1)).toMatchObject({
    id: second.selectedId, text: "New text", locks: { position: false, content: false, size: false },
  });
  expect(second.spec.elements.slice(0, -2)).toEqual(sample.elements);
  expect(second.spec.revision).toBe(sample.revision);
});

it("duplicates locked text with its appearance, without sharing the original locks or clipping at the page edge", () => {
  const locked = editLayer(sample, "poster-title", "lock", true).spec;
  const title = locked.elements.find(el => el.id === "poster-title")!;
  title.frame = { x: 900, y: 1100, width: 180, height: 250, rotation: -15, opacity: 0.4 };
  const result = editLayer(locked, title.id, "duplicate", true);
  expect(result.spec.elements.at(-1)).toEqual({
    ...title, id: result.selectedId, frame: { ...title.frame, x: 876, y: 1076 },
    locks: { position: false, size: false, content: false },
  });
  expect(title.locks).toEqual({ position: true, size: true, content: true });
  expect(title.frame.x).toBe(900);
});

it("deletes every text layer including the title and keeps the remaining IDs", () => {
  let current = sample;
  for (const element of sample.elements.filter(el => el.kind === "text")) {
    const result = editLayer(current, element.id, "delete", true);
    expect(result.spec.elements).toEqual(current.elements.filter(el => el !== element));
    expect(result.selectedId).toBe(result.spec.elements.find(el => el.kind === "text")?.id ?? "");
    current = result.spec;
  }
  expect(current.elements).toEqual(sample.elements.filter(el => el.kind !== "text"));
  expect(editLayer(current, "", "add", true).spec.elements.at(-1)?.kind).toBe("text");
});

it("swaps adjacent text slots across artwork while leaving every shape in place", () => {
  const text = sample.elements.filter(el => el.kind === "text");
  const moved = editLayer(sample, text[0].id, "forward", false);
  expect(moved.selectedId).toBe(text[0].id);
  expect(moved.spec.elements.filter(el => el.kind === "text")).toEqual([text[1], text[0], ...text.slice(2)]);
  sample.elements.forEach((el, index) => {
    if (el.kind !== "text") expect(moved.spec.elements[index]).toBe(el);
  });
  expect(editLayer(moved.spec, text[0].id, "backward", false).spec).toEqual(sample);
  expect(editLayer(sample, text[0].id, "backward", false).spec).toBe(sample);
  expect(editLayer(sample, text.at(-1)!.id, "forward", false).spec).toBe(sample);
});

it("blocks mutations that would shift a locked index and allows them after unlock", () => {
  const [first, second] = sample.elements.filter(el => el.kind === "text");
  const locked = editLayer(sample, second.id, "lock", false).spec;
  for (const command of ["delete", "forward", "backward"] as const) {
    expect(editLayer(locked, second.id, command, false).spec).toBe(locked);
  }
  expect(editLayer(locked, first.id, "delete", false).spec).toBe(locked);
  expect(editLayer(locked, first.id, "forward", false).spec).toBe(locked);
  expect(editLayer(locked, second.id, "lock", false).spec).toEqual(sample);
});

it("ignores missing or non-text targets and observes the 500 element schema limit", () => {
  for (const id of ["missing", "poster-background"]) {
    for (const command of ["duplicate", "delete", "lock", "forward", "backward"] as const) {
      expect(editLayer(sample, id, command, true).spec).toBe(sample);
    }
  }
  const full = { ...sample, elements: Array.from({ length: 500 }, (_, i) =>
    ({ ...sample.elements.find(el => el.kind === "text")!, id: String(i) })) };
  expect(editLayer(full, "0", "add", true).spec).toBe(full);
  expect(editLayer(full, "0", "duplicate", true).spec).toBe(full);
});
