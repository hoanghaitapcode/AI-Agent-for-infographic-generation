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
  const refs = {analysisId:"analysis", sourceId:"source", briefId:"brief", directionId:null, directionSetId:null};
  const bound = {...scope,...refs, version:1, outlineId:null, approvedOutlineId:null};
  let version = 0;
  const analysisJob = {...job,id:"analysis-job",result:{resourceType:"analysis",id:"analysis"}};
  const outlineJob = {...job,id:"outline-job",kind:"outline",inputRefs:refs,baseWorkspaceVersion:1,result:{resourceType:"outline",id:"outline"}};
  const line = {id:"line",text:"Kick-off",origin:"source",unitIds:[],preservedFactIds:[]};
  const brief = {audience:"Fans",goal:"guide",contentLanguage:"en",detail:"standard",desiredPageCount:"auto",mustKeepNotes:[]};
  let saved: unknown;
  const savedWorkspace = {...bound,version:2,outlineId:"saved"};
  const content = {schemaVersion:"structured-v2",brief,pagePlan:{budget:650,pageCount:1,reason:"One page"},
    pages:[{id:"p1", title:"Sport", sections:[{...line,id:"s1",text:"",heading:"",textLabels:[line]}]}]};
  await page.route("**/api/v1/**", route => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    const send = (json:unknown) => route.fulfill({json});
    if (request.method() !== "GET") writes.push(path.split("/").pop()!);
    if (path.endsWith("/auth/me")) return send({user:{id:projectId, displayName:"Me", email:"test@example.org"}});
    if (path.endsWith("/capabilities")) return send({providerMode:"mock",imageGeneration:{available:true,providerMode:"mock"}});
    if (path === base) return send({project});
    if (path.endsWith("/artifacts")) return send({items:[artifact]});
    if (path.endsWith(artifactId)) {
      if (request.method() === "PATCH") Object.assign(artifact, request.postDataJSON());
      return send({artifact});
    }
    if (path.endsWith("/document")) return send({...sample, documentId:artifactId, elements:[]});
    if (path.endsWith("/jobs/latest")) return send({job:null});
    if (path.endsWith("/image-versions")) return send({items:[]});
    if (path.endsWith("/workspace") && request.method() === "PUT") {
      version = bound.version;
      return send({workspace:bound});
    }
    if (path.endsWith("/jobs/analysis-job") || (path.endsWith("/content-analysis-jobs") && artifact.prompt === "Football clubs")) return send({job:{...analysisJob,baseWorkspaceVersion:version}});
    if (path.endsWith("/analyses/analysis")) return send({analysis:{...scope,...refs,id:"analysis",contentInput:{prompt:artifact.prompt, sourceId:null},
      units:[], ambiguities:[], unmetMustKeepNotes:[], topic:"Football clubs", mainMessage:"Team sports",
      evaluation:{decision:"enrich",reason:"Few details",origins:{topic:"prompt",mainMessage:"inferred",goal:"inferred",audience:"inferred",contentLanguage:"inferred"},
        brief:{audience:"Fans",goal:"guide",contentLanguage:"en"}}}});
    if (path.endsWith("/sources/source")) return send({source:{...scope,id:"source",text:artifact.prompt}});
    if (path.endsWith("/briefs/brief")) return send({brief:{...scope,id:"brief",mustKeepNotes:[]}});
    if (path.endsWith("/outline-jobs") || path.endsWith("/jobs/outline-job")) return send({job:outlineJob});
    if (path.endsWith("/outlines/outline")) return send({outline:{...scope,...refs,...content,id:"outline",status:"draft"},issues:[]});
    if (path.endsWith("/outline-drafts")) {
      saved = {...scope,...refs,...request.postDataJSON().content,id:"saved",status:"draft"};
      return send({outline:saved,workspace:savedWorkspace,issues:[]});
    }
    if (path.endsWith("/outlines/saved")) return send({outline:saved,issues:[]});
    if (path.endsWith("/jobs")) return send({items:[]});
    if (path.endsWith("/workspace")) return send({workspace:saved ? savedWorkspace : {...scope,version:0}, articlePlanning:{enabled:true,schemaVersion:1}});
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
  await prompt.fill("Football clubs");
  await page.getByRole("button",{name:/analy[sz]e again/i}).click({timeout:5000});
  const label = page.getByRole("textbox",{name:/Text label/});
  await expect(label).toBeVisible();
  await label.fill("Edited line");
  const goal = page.getByRole("combobox",{name:"Purpose"});
  await goal.selectOption("summarize");
  const audience = page.getByRole("textbox", {name:"Audience"});
  await audience.fill("Coaches");
  await page.getByRole("button", {name:/analy[sz]e again/i}).click();
  await expect(page.getByText("Kick-off", {exact:true})).toBeVisible();
  await page.getByRole("button", {name:"Discard proposal"}).click();
  await expect(page.getByRole("button", {name:"Accept proposal"})).toHaveCount(0);
  await expect(audience).toHaveValue("Coaches");
  await quick.click();
  await review.click();
  await expect(label).toHaveValue("Edited line");
  await page.getByRole("button",{name:"Save draft"}).click();
  await expect.poll(() => writes).toEqual(["content-analysis-jobs",artifactId,"content-analysis-jobs","workspace","outline-jobs","content-analysis-jobs","outline-jobs","outline-drafts"]);
  await expect(page.getByRole("button",{name:"Save draft"})).toBeDisabled();
  await page.reload();
  await review.click();
  await expect(label).toHaveValue("Edited line");
  await expect(goal).toHaveValue("summarize");
  await expect(audience).toHaveValue("Coaches");
  expect(writes).toHaveLength(8);
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width);
});
