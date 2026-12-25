import { expectSampleGrid } from "./sample-grid";
import { expect, test } from "../fixtures";
import sample from "../../../docs/contracts/fixtures/document-example.json";

const projectId = "11111111-1111-4111-8111-111111111111";
const artifactId = "44444444-4444-4444-8444-444444444444";
const previousId = "55555555-5555-4555-8555-555555555555";
const assetId = "66666666-6666-4666-8666-666666666666";
const project = { id: projectId, name: "Project", createdAt: "2026-10-25T00:00:00Z", updatedAt: "2026-10-25T00:00:00Z" };
const artifact = { ...project, id: artifactId, projectId, prompt: "Football clubs", revision: 1 };
const preset = (id: string) => ({ id, en: id, vi: id, instruction: id });
const layouts = [{ ...preset("linear-progression"), variants: ["process", "timeline"].map(preset) }, preset("bento-grid"), preset("hub-spoke")];
const styles = ["chalkboard", "craft-handmade", "technical-schematic"].map(id => ({ ...preset(id), group: 1, recommendedLayout: "bento-grid" }));
const assetUrl = "/api/v1/assets/" + assetId;
const suggestions = [
  { layoutId: "linear-progression", variantId: "timeline", styleId: "chalkboard", reason: "Show the years." },
  { layoutId: "bento-grid", styleId: "craft-handmade", reason: "Compare the clubs." },
  { layoutId: "hub-spoke", styleId: "technical-schematic", reason: "Show the connections." },
];

for (const width of [390, 1440]) test("Quick previews suggestions and reuses old designs at " + width, async ({ page, context, baseURL }) => {
  await page.setViewportSize({ width, height: 900 });
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const writes: string[] = [];
  let historyReads = 0;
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
    if (path.endsWith("/image-versions")) return send({ items: [], nextBefore: null });
    if (path.endsWith("/images/suggest-designs")) return send({ recommendations: suggestions });
    if (path.endsWith("/images/previous-designs")) {
      historyReads++;
      return send({ items: [{ id: previousId, assetUrl, projectName: "Old project", layoutId: "hub-spoke", variantId: "", styleId: "technical-schematic" }], nextBefore: null });
    }
    if (path === assetUrl) return route.fulfill({ contentType: "image/svg+xml", body: '<svg xmlns="http://www.w3.org/2000/svg" width="50" height="50"><rect width="50" height="50" fill="blue"/></svg>' });
    return route.fulfill({ status: 404 });
  });
  await page.goto(`/projects/${projectId}/artifacts/${artifactId}`);
  const preview = page.getByRole("region", { name: "Design preview" });
  await expect(page.getByText("Example prompts", { exact: true })).toHaveCount(0);
  await expect(page.getByLabel("Add illustration to")).toHaveCount(0);
  await preview.getByRole("button", { name: "Browse layouts and styles" }).click({ timeout: 15000 });
  await expectSampleGrid(page, "Football clubs", styles.length);
  expect(writes).toEqual([]);
  await preview.getByRole("button", { name: "Close samples" }).click();

  await page.getByRole("button", { name: "Suggest designs" }).click();
  const suggestion = page.getByRole("button", { name: /Show the years/ });
  await expect(suggestion.locator("img")).toHaveAttribute("src", /^data:image\/svg\+xml/);
  await suggestion.click();
  await expect(page.getByLabel("Infographic layout")).toHaveValue("linear-progression");
  await expect(page.getByLabel("Layout variant")).toHaveValue("timeline");
  await expect(preview.locator("figcaption")).toContainText("timeline · chalkboard");

  expect(historyReads).toBe(0);
  await preview.getByRole("tab", { name: "Previous designs" }).click();
  const old = preview.getByRole("button", { name: "hub-spoke · technical-schematic · Old project" });
  await expect(old.locator("img")).toHaveAttribute("src", assetUrl);
  await old.click();
  await expect(page.getByLabel("Infographic layout")).toHaveValue("hub-spoke");
  await expect(preview.locator("figcaption")).toContainText("hub-spoke · technical-schematic");
  await expect(page.locator("#generation-prompt")).toHaveValue("Football clubs");
  expect(historyReads).toBe(1);
  expect(writes.filter(path => !path.startsWith("PATCH "))).toEqual([`POST /api/v1/projects/${projectId}/images/suggest-designs`]);
});
