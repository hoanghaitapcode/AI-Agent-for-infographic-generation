import { expect, type Page } from "../fixtures";

export async function expectSampleGrid(page: Page, prompt: string, count: number) {
  const preview = page.getByRole("region", { name: "Design preview" });
  const images = preview.getByRole("tabpanel", { name: "SVG samples" }).locator("img");
  await expect(images).toHaveCount(count);
  for (const ratio of ["1:1", "4:5", "9:16", "16:9"]) {
    await preview.getByLabel("Sample ratio").selectOption(ratio);
    const sources = await images.evaluateAll(nodes => nodes.map(node => (node as HTMLImageElement).src));
    expect(new Set(sources).size).toBe(count);
    for (const source of sources) {
      expect(source.startsWith("data:image/svg+xml")).toBe(true);
      expect(decodeURIComponent(source)).toContain("The AI era");
      expect(decodeURIComponent(source)).not.toContain(prompt);
    }
    const dimensions = await images.evaluateAll(nodes => Promise.all(nodes.map(async node => {
      const image = node as HTMLImageElement;
      await image.decode();
      return [image.naturalWidth, image.naturalHeight, image.clientWidth > 0 && image.clientHeight > 0];
    })));
    const [w, h] = ratio.split(":").map(Number);
    for (const [x, y, visible] of dimensions) {
      expect(visible).toBe(true);
      expect(Number(x) * h).toBe(Number(y) * w);
    }
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(page.viewportSize()!.width);
  }
}
