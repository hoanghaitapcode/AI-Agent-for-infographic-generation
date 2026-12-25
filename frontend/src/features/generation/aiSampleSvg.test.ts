import { expect, it } from "vitest";
import metadata from "../../../../backend/internal/layouts/metadata.json";
import styles from "../../../../backend/internal/layouts/styles.json";
import { aiSampleSvg } from "./aiSampleSvg";

it("renders all 462 distinct layout and style samples in the backend catalog", () => {
  const parser = new DOMParser();
  const samples = new Set<string>();
  expect(metadata.layouts).toHaveLength(21);
  expect(styles).toHaveLength(22);
  for (const { id: layout } of metadata.layouts) {
    for (const { id: style } of styles) {
      const svg = aiSampleSvg(layout, style);
      if (!svg) throw new Error(`Missing sample for ${layout} × ${style}`);
      const doc = parser.parseFromString(svg, "image/svg+xml");
      expect(doc.querySelector("parsererror"), `${layout} × ${style}`).toBeNull();
      expect(doc.querySelector("title")?.textContent).toBe("Thời đại AI");
      expect(doc.querySelector("foreignObject, image, script")).toBeNull();
      samples.add(svg);
    }
  }
  expect(samples.size).toBe(462);
});
