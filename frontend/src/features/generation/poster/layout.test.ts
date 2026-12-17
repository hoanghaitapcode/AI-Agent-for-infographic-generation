import { describe, expect, it } from "vitest";
import type { DocumentSpec } from "@/features/editor/types";
import { promptLength } from "@/lib/constants/generation";
import { buildBackgroundPrompt, buildPosterSpec, POSTER_LIMITS, type PosterInput } from "./layout";

const base: DocumentSpec = {
  schemaVersion: 1, documentId: "01234567-1234-1234-1234-0123456789ab", revision: 7,
  canvas: { width: 640, height: 480, backgroundColor: "#FFFFFF" },
  theme: { fontFamily: "Inter", primaryColor: "#000000" }, elements: [],
};
const assetId = "c0000000-1234-1234-1234-0123456789ab";
const input: PosterInput = {
  structure: "sequence", title: "Giấy cũ thành giấy mới", tone: "light", style: "Minh hoạ màu nước",
  sections: [
    { heading: "Phân loại", body: "Thu gom và phân loại giấy cũ." },
    { heading: "Nghiền", body: "Nghiền giấy với nước để tạo thành bột giấy." },
    { heading: "Ép và sấy", body: "Ép bột thành tấm rồi sấy khô để tạo giấy mới." },
    { heading: "Tái sử dụng", body: "" },
  ],
};

describe("Editable poster layout", () => {
  it.each(["sequence", "editorial", "comparison"] as const)("keeps %s layers editable within the page", structure => {
    const sections = input.sections.slice(0, structure === "comparison" ? 2 : 4);
    const spec = buildPosterSpec(base, { ...input, structure, sections }, assetId);
    expect(spec).toMatchObject({
      schemaVersion: 1, documentId: base.documentId, revision: 7, canvas: { width: 1080, height: 1350 },
    });
    expect(spec.elements[0]).toMatchObject({
      kind: "image", fit: "cover", id: "poster-background", assetId,
      frame: { x: 0, y: 0, width: 1080, height: 1350 },
    });
    expect(spec.elements.filter(e => e.kind === "image")).toHaveLength(1);
    const ids = new Set(spec.elements.map(el => el.id));
    expect(ids.size).toBe(spec.elements.length);
    for (const { id, frame, locks } of spec.elements) {
      expect(id).toMatch(/^poster-[a-z0-9-]{1,57}$/);
      expect(locks).toEqual({ position: false, size: false, content: false });
      expect(frame.x).toBeGreaterThanOrEqual(0);
      expect(frame.y).toBeGreaterThanOrEqual(0);
      expect(frame.width).toBeGreaterThan(0);
      expect(frame.height).toBeGreaterThan(0);
      expect(frame.x + frame.width).toBeLessThanOrEqual(spec.canvas.width);
      expect(frame.y + frame.height).toBeLessThanOrEqual(spec.canvas.height);
    }
    const text = spec.elements.filter(e => e.kind === "text");
    expect(text).toContainEqual(expect.objectContaining({ id: "poster-title", text: input.title }));
    sections.forEach(({ heading, body }, i) => {
      expect(text).toContainEqual(expect.objectContaining({ id: `poster-heading-${i + 1}`, text: heading }));
      expect(text).toContainEqual(expect.objectContaining({ id: `poster-body-${i + 1}`, text: body }));
    });
    expect(base.elements).toEqual([]);
  });

  it("preserves the whole input as one JSON line and describes the 3:4 cover crop", () => {
    const value = { ...input, title: '“Giấy cũ”\nthành giấy mới' };
    const prompt = buildBackgroundPrompt(value);
    const [header, plan] = prompt.split("\n");
    expect(header).toBe("InfoCraft text-free background v1");
    expect(JSON.parse(plan)).toEqual(value);
    expect(prompt).toContain("Draw no text");
    expect(prompt).toContain("Section 1 artwork at x 3–40%, y 24–40%. Reserve x 45–94%");
    expect(prompt).toContain("Section 2 artwork at x 60–97%");
    expect(prompt).toContain("Section 4 artwork");
    expect(prompt).not.toContain(assetId);
  });

  it("fits full-length Vietnamese copy in the provider budget and reduces font sizes", () => {
    const long: PosterInput = {
      ...input, tone: "dark", title: "Ừ".repeat(POSTER_LIMITS.title), style: "ạ".repeat(POSTER_LIMITS.style),
      sections: input.sections.map(() => ({ heading: "Ế".repeat(POSTER_LIMITS.heading), body: "ỳ".repeat(POSTER_LIMITS.body) })),
    };
    const spec = buildPosterSpec(base, long, assetId);
    const prompt = buildBackgroundPrompt(long);
    expect(prompt).toContain(spec.canvas.backgroundColor);
    expect(prompt).toContain(spec.theme.primaryColor);
    expect(promptLength(prompt)).toBeLessThan(3500);
    const title = spec.elements.find(e => e.id === "poster-title");
    expect(title?.kind === "text" && title.style.fontSize).toBeLessThan(84);
  });

  it("rejects unsupported counts before an image request", () => {
    expect(() => buildBackgroundPrompt({ ...input, structure: "comparison" })).toThrow("invalid_poster_sections");
    expect(() => buildPosterSpec(base, { ...input, sections: [] }, assetId)).toThrow("invalid_poster_sections");
  });
});
