import { expect, it } from "vitest";
import { examples } from "./model";
import { findPanels, readableInk } from "./panels";

function background() {
  const width = 512, height = 640;
  const data = new Uint8ClampedArray(width * height * 4).fill(255);
  function paint(x: number, y: number, w: number, h: number, value: number) {
    for (let row = y; row < y + h; row++) data.fill(value, (row * width + x) * 4, (row * width + x + w) * 4);
  }
  return { image: { width, height, data } as ImageData, paint };
}

it("measures offset painted panels, including dark labels, without guessing the remaining positions", () => {
  const { image, paint } = background();
  paint(60, 16, 392, 80, 32);
  paint(224, 132, 268, 124, 202);
  const panels = findPanels(examples.sequence, image);
  expect(panels[0]).toMatchObject({ x: 127, y: 34, width: 826, height: 168 });
  expect(panels[1]).toMatchObject({ x: 473, y: 278, width: 565, height: 261 });
  expect(panels.slice(2)).toEqual([undefined, undefined]);
  expect(readableInk("#111111", panels[0]!)).toBe("#FFFFFF");
  expect(readableInk("#111111", panels[1]!)).toBe("#111111");
  expect(readableInk("#CCCCCC", panels[1]!)).toBe("#101C16");
});

it("does not turn a blank page, one patch or an illustration into a set of labels", () => {
  const { image, paint } = background();
  expect(findPanels(examples.sequence, image)).toEqual([]);
  paint(60, 16, 392, 80, 80);
  expect(findPanels(examples.sequence, image)).toEqual([]);
  paint(224, 132, 268, 124, 145);
  for (let x = 224; x < 492; x += 12) paint(x, 132, 4, 124, 10);
  expect(findPanels(examples.sequence, image)).toEqual([]);
});
