import { expect, test } from "../fixtures";
import sample from "../../../docs/contracts/fixtures/document-example.json";

const projectId = "11111111-1111-4111-8111-111111111111";
const artifactId = "44444444-4444-4444-8444-444444444444";
const project = { id: projectId, name: "Project", createdAt: "2026-10-25T00:00:00Z", updatedAt: "2026-10-25T00:00:00Z" };
const artifact = { ...project, id: artifactId, projectId, prompt: "Football clubs", revision: 1 };
const preset = (id: string) => ({ id, en: id, vi: id, instruction: id });
const layouts = [{ ...preset("linear-progression"), variants: ["process", "timeline"].map(preset) }, preset("bento-grid"), preset("hub-spoke")];
const styles = ["chalkboard", "craft-handmade", "technical-schematic"].map(id => ({ ...preset(id), group: 1, recommendedLayout: "bento-grid" }));

for (const width of [390, 1440]) test("Quick compares local samples without AI at " + width, async ({ page, context, baseURL }) => {
  await page.setViewportSize({ width, height: 900 });
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const writes: string[] = [];
  await page.route("**/api/v1/**", route => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    const send = (json: unknown) => route.fulfill({ json });
    if (request.method() !== "GET") writes.push(request.method() + " " + path);
    if (path.endsWith("/auth/me")) return send({ user: { id: projectId, displayName: "Me", email: "test@example.org" } });
    if (path.endsWith("/capabilities")) return send({ providerMode: "mock", imageGeneration: { available: true, providerMode: "mock", layouts, styles } });
    if (path.endsWith(projectId)) return send({ project });
    if (path.endsWith("/artifacts")) return send({ items: [artifact] });
    if (path.endsWith(artifactId)) return send({ artifact: { ...artifact, ...(request.method() === "PATCH" && request.postDataJSON()) } });
    if (path.endsWith("/document")) return send({ ...sample, documentId: artifactId, elements: [] });
    if (path.endsWith("/jobs/latest")) return send({ job: null });
    if (path.endsWith("/image-versions")) return send({ items: [] });
    return route.fulfill({ status: 404 });
  });
  await page.goto(`/projects/${projectId}/artifacts/${artifactId}`);
  const preview = page.getByRole("region", { name: "Design preview" });
  await preview.getByRole("button", { name: "Compare 9 samples" }).click({ timeout: 15000 });
  const images = preview.getByRole("img");
  await expect(images).toHaveCount(9);
  for (const ratio of ["1:1", "4:5", "9:16", "16:9"]) {
    await preview.getByLabel("Sample ratio").selectOption(ratio);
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
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width);
  }
  expect(writes).toEqual([]);
  await preview.getByRole("button", { name: /Process.*Chalkboard/ }).click();
  await expect(page.getByLabel("Infographic layout")).toHaveValue("linear-progression");
  await expect(page.locator("#generation-prompt")).toHaveValue("Football clubs");
  await preview.getByRole("button", { name: "Close comparison" }).click();
  await expect(preview.getByText(/Process.*Chalkboard.*16:9/)).toBeVisible();
  await expect(preview.getByRole("button", { name: /Apply/ })).toHaveCount(0);
  expect(writes.filter(path => !path.startsWith("PATCH "))).toEqual([]);
});
