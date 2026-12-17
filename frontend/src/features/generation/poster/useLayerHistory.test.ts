import { act, renderHook } from "@testing-library/react";
import { useState } from "react";
import { expect, it, vi } from "vitest";
import { standardDocumentFixture as base } from "@/features/editor/fixtures/standardFixture";
import type { DocumentSpec } from "@/features/editor/types";
import { useLayerHistory } from "./useLayerHistory";

const setup = () => renderHook(() => {
  const [spec, setSpec] = useState(base);
  return { spec, setSpec, ...useLayerHistory(spec, setSpec) };
}).result;

const move = (spec: DocumentSpec, x: number) => ({
  ...spec, elements: spec.elements.map((el, i) => i === 0 ? { ...el, frame: { ...el.frame, x } } : el),
});
const type = (spec: DocumentSpec, text: string) => ({
  ...spec, elements: spec.elements.map((el, i) => i === 0 && el.kind === "text" ? { ...el, text } : el),
});

it("treats a complete drag as one step, including batched changes and no-op clicks", () => {
  const result = setup();
  act(() => {
    result.current.gesture(true);
    result.current.gesture(false);
    result.current.change(base);
  });
  expect(result.current.canUndo).toBe(false);
  act(() => {
    result.current.gesture(true);
    result.current.change(move(base, 100));
    result.current.change(move(base, 125));
  });
  const final = move(base, 200);
  act(() => {
    result.current.change(final);
    result.current.gesture(false);
  });
  act(result.current.undo);
  expect(result.current.spec).toBe(base);
  expect(result.current.canUndo).toBe(false);
  expect(result.current.canRedo).toBe(true);
  act(result.current.redo);
  expect(result.current.spec).toBe(final);
  expect(result.current.canRedo).toBe(false);
});

it("coalesces typing in one text layer until a pause or a non-text edit", () => {
  const clock = vi.spyOn(Date, "now").mockReturnValue(100);
  const result = setup();
  act(() => result.current.change(type(base, "C")));
  const word = type(base, "Cốm");
  act(() => result.current.change(word));
  clock.mockReturnValue(1100);
  const sentence = type(base, "Cốm làng Vòng");
  act(() => result.current.change(sentence));
  act(() => result.current.change(move(sentence, 150)));
  act(result.current.undo);
  expect(result.current.spec).toBe(sentence);
  act(result.current.undo);
  expect(result.current.spec).toBe(word);
  act(result.current.undo);
  expect(result.current.spec).toBe(base);
});

it("discards the redo branch on a new edit, and clears both stacks without changing the draft", () => {
  const result = setup();
  const first = move(base, 1);
  act(() => result.current.change(first));
  act(() => result.current.change(move(base, 2)));
  act(result.current.undo);
  act(() => result.current.change(move(base, 3)));
  expect(result.current.canRedo).toBe(false);
  act(result.current.undo);
  expect(result.current.spec).toBe(first);
  act(result.current.clear);
  expect(result.current.canUndo).toBe(false);
  expect(result.current.canRedo).toBe(false);
  act(result.current.redo);
  act(result.current.undo);
  expect(result.current.spec).toBe(first);
});

it("never publishes stale drafts after an external revision change", () => {
  const result = setup();
  act(() => result.current.change(move(base, 1)));
  const saved = { ...base, revision: base.revision + 1 };
  act(() => result.current.setSpec(saved));
  expect(result.current.canUndo).toBe(false);
  act(result.current.undo);
  act(() => result.current.change(base));
  expect(result.current.spec).toBe(saved);
  act(() => result.current.change(move(saved, 2)));
  act(result.current.undo);
  expect(result.current.spec).toBe(saved);
  expect(result.current.canUndo).toBe(false);
});

it("keeps a bounded window for long sessions", () => {
  const result = setup();
  act(() => { for (let i = 0; i < 60; i++) result.current.change(move(base, i)); });
  act(() => { for (let i = 0; i < 60; i++) result.current.undo(); });
  expect(result.current.spec).toEqual(move(base, 9));
  expect(result.current.canUndo).toBe(false);
});
