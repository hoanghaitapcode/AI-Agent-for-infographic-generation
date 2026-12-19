import { expect, test } from "../fixtures";
import sample from "../../../docs/contracts/fixtures/document-example.json";

const projectId = "11111111-1111-4111-8111-111111111111";
const artifactId = "44444444-4444-4444-8444-444444444444";
const project = { id:projectId, name:"Project", createdAt:"2026-10-25T00:00:00Z", updatedAt:"2026-10-25T00:00:00Z" };

for (const width of [1366, 390]) test("Studio shares input and keeps Guided state at " + width, async ({page, context, baseURL}) => {
  await page.setViewportSize({width, height:844});
  await context.addCookies([{name:"infocraft_locale", value:"en", url:baseURL!}]);
  const artifact = {...project, id:artifactId, projectId, prompt:"Football", revision:1};
  const writes:string[] = [];
  const scope = {projectId, artifactId};
  const base = "/api/v1/projects/" + projectId;
  const job = {...scope,kind:"analysis", id:"job", baseWorkspaceVersion:0,
    status:"succeeded", result:{resourceType:"analysis",id:"clarify"}};
  await page.route("**/api/v1/**", route => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    const send = (json:unknown) => route.fulfill({json});
    if (request.method() !== "GET") writes.push(path.split("/").pop()!);
    if (path.endsWith("/auth/me")) return send({user:{id:projectId, displayName:"Me", email:"test@example.org"}});
    if (path.endsWith("/capabilities")) return send({providerMode:"mock",imageGeneration:{available:true,providerMode:"mock"}});
    if (path === base) return send({project});
    if (path.endsWith("/artifacts")) return send({items:[artifact]});
    if (path.endsWith(artifactId)) return send({artifact});
    if (path.endsWith("/document")) return send({...sample, documentId:artifactId, elements:[]});
    if (path.endsWith("/jobs/latest")) return send({job:null});
    if (path.endsWith("/image-versions")) return send({items:[]});
    if (path.endsWith("/workspace")) return send({workspace:{...scope,version:0}, articlePlanning:{enabled:true,schemaVersion:1}});
    if (path.endsWith("/content-analysis-jobs") || path.endsWith("/jobs/job")) return send({job});
    if (path.endsWith("/analyses/clarify")) return send({analysis:{...scope,id:"clarify", contentInput:{prompt:"Football",sourceId:null},
      evaluation:{decision:"clarify",reason:"Which team?"}}});
    return route.fallback();
  });
  await page.goto(`/projects/${projectId}/artifacts/${artifactId}`);
  const review = page.getByRole("button",{name:"Review content first"});
  const quick = page.getByRole("button",{name:"Quick Generate"});
  await expect(quick).toHaveAttribute("aria-pressed","true",{timeout:25000});
  await review.click();
  const source = page.locator("#studio-source");
  await source.fill("x".repeat(50001));
  await expect(page.getByText("Source exceeds 50,000 characters.")).toBeVisible();
  await quick.click();
  await review.click();
  expect((await source.inputValue()).length).toBe(50001);
  await source.fill("");
  const prompt = page.locator("#generation-prompt");
  await prompt.fill("x".repeat(10001));
  await expect(page.getByText("Prompt exceeds 10,000 characters.")).toBeVisible();
  await prompt.fill("Football");
  expect(writes).toEqual([]);
  await page.getByRole("button",{name:/analy[sz]e content/i}).click({timeout:5000});
  await expect(page.getByText("Which team?")).toBeVisible();
  expect(writes).toEqual(["content-analysis-jobs"]);
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width);
});
