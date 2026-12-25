import { expectSampleGrid } from "./sample-grid";
import { expect, test, type Page } from "../fixtures";
import sample from "../../../docs/contracts/fixtures/document-example.json";

const projectId = "11111111-1111-4111-8111-111111111111";
const artifactId = "44444444-4444-4444-8444-444444444444";
const project = { id:projectId, name:"Project", createdAt:"2026-10-25T00:00:00Z", updatedAt:"2026-10-25T00:00:00Z" };

const guidedStyles = ["chalkboard","craft-handmade","technical-schematic","kawaii"].map(id =>
  ({id,en:id,vi:id,instruction:id,group:1,recommendedLayout:"bento-grid"}));

async function mockStudio(page: Page, existing: boolean | "approved" = false, pageCount = 1, prompt = existing ? "Football clubs" : "Football") {
  const artifact = {...project, id:artifactId, projectId, prompt, revision:1};
  const writes:string[] = [];
  const scope = {projectId, artifactId};
  const base = "/api/v1/projects/" + projectId;
  const job = {...scope,kind:"analysis", id:"job", baseWorkspaceVersion:0,
    status:"succeeded", result:{resourceType:"analysis",id:"clarify"}};
  const refs = {analysisId:"analysis", sourceId:"source", briefId:"brief", directionId:null, directionSetId:null};
  const bound = {...scope,...refs, version:1, outlineId:null, approvedOutlineId:null};
  let version = existing ? 1 : 0;
  const analysisJob = {...job,id:"analysis-job",result:{resourceType:"analysis",id:"analysis"}};
  const outlineJob = {...job,id:"outline-job",kind:"outline",inputRefs:refs,baseWorkspaceVersion:1,result:{resourceType:"outline",id:"outline"}};
  const evidence = [{sourceId:"source",start:0,end:8,quote:"Kick-off"}];
  const unit = {id:"event",text:"Opening event",priority:"required",evidence,facts:[{id:"fact",literal:"Kick-off"}]};
  const line = {id:"line",text:"Kick-off",origin:"source",unitIds:["event"],preservedFactIds:["fact"],evidence};
  const brief = {audience:"Fans",goal:"guide",contentLanguage:"en",detail:"standard",desiredPageCount:"auto",mustKeepNotes:[]};
  let saved: typeof content & {status:string; acknowledgments:string[]} | undefined;
  const savedWorkspace = {...bound,version:2,outlineId:"saved",approvedOutlineId:null as string | null};
  const initialLine = existing ? line : {...line,unitIds:[],preservedFactIds:[],evidence:[]};
  const content = {schemaVersion:"structured-v2",brief,pagePlan:{budget:650,pageCount:1,reason:"One page"},
    pages:[{id:"p1", title:"Sport", sections:[{...initialLine,id:"s1",text:"",heading:"",textLabels:[initialLine]}]}]};
  const history = { evidence:[],unitIds:[],preservedFactIds:[], id:"history", text:"Founded in 1901", origin:"ai_enriched" };
  const first = content.pages[0];
  const second = {id:"p2", title:"History", sections:[{...history,id:"s2",heading:"",text:"",textLabels:[history]}]};
  const original = existing ? {...content, pages:[{...first,sections:[...first.sections,...second.sections]}]} : content;
  if (existing === "approved") {
    const approved = {...scope,...refs,...content, ...(pageCount === 2 && {pages:[first,second],pagePlan:{...content.pagePlan,pageCount}}),id:"saved",status:"approved",acknowledgments:[],contentHash:"saved-hash",contentHashVersion:"v2"};
    saved = approved;
    savedWorkspace.approvedOutlineId = "saved";
    savedWorkspace.version = 3;
  }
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
      units:existing ? [unit] : [], ambiguities:[], unmetMustKeepNotes:[], topic:"Football clubs", mainMessage:"Team sports",
      evaluation:{decision:"enrich",reason:"Few details",origins:{topic:"prompt",mainMessage:"inferred",goal:"inferred",audience:"inferred",contentLanguage:"inferred"},
        brief:{audience:"Fans",goal:"guide",contentLanguage:"en"}}}});
    if (path.endsWith("/sources/source")) return send({source:{...scope,id:"source",text:existing ? "Kick-off" : artifact.prompt}});
    if (path.endsWith("/briefs/brief")) return send({brief:{...scope,id:"brief",mustKeepNotes:[]}});
    if (path.endsWith("/outline-jobs") || path.endsWith("/jobs/outline-job")) return send({job:outlineJob});
    if (path.endsWith("/outlines/outline")) return send({outline:{...scope,...refs,...original,id:"outline",status:"draft"},issues:[]});
    if (path.endsWith("/outlines/outline/preview") && request.postDataJSON().pageCount === 2) {
      return send({suggestions:[], issues:[], content:{...content, pages:[first,second],
        pagePlan:{...content.pagePlan,pageCount:2,reason:"Separate the history"}}});
    }
    if (path.endsWith("/outline-drafts")) {
      if (existing === "approved") {
        savedWorkspace.outlineId = "revised";
        savedWorkspace.approvedOutlineId = null;
        savedWorkspace.version++;
      }
      const id = savedWorkspace.outlineId;
      saved = {...scope,...refs,...request.postDataJSON().content,id,status:"draft",contentHash:id+"-hash",contentHashVersion:"v2"};
      return send({outline:saved,workspace:savedWorkspace,issues:[]});
    }
    if (saved && path.endsWith("/outlines/"+savedWorkspace.outlineId+"/approve")) {
      saved.status = "approved";
      saved.acknowledgments = request.postDataJSON().acknowledgments;
      savedWorkspace.version++;
      savedWorkspace.approvedOutlineId = savedWorkspace.outlineId;
      return send({outline:saved,workspace:savedWorkspace,issues:[]});
    }
    if (path.endsWith("/outlines/"+savedWorkspace.outlineId)) return send({outline:saved,issues:[]});
    if (path.endsWith("/generation-batches") && request.method() === "GET") return send({items:[]});
    if (path.endsWith("/jobs")) return send({items:[]});
    if (path.endsWith("/workspace")) return send({workspace:saved ? savedWorkspace : existing ? {...bound,outlineId:"outline"} : {...scope,version:0}, articlePlanning:{enabled:true,schemaVersion:1}, generationBatch:existing === 'approved' ? {enabled:true,guidedEnabled:true,styles:guidedStyles,providerMode:'mock',maxPages:5,compilerVersion:'test'} : undefined});
    if (path.endsWith("/content-analysis-jobs") || path.endsWith("/jobs/job")) return send({job});
    if (path.endsWith("/analyses/clarify")) return send({analysis:{...scope,id:"clarify", contentInput:{prompt:"Football",sourceId:null},
      evaluation:{decision:"clarify",reason:"Which team?"}}});
    return route.fallback();
  });
  return writes;
}

const recommendations = [
  {layoutId:"linear-progression",variantId:"process",styleId:"chalkboard",reason:"Show each step"},
  {layoutId:"bento-grid",styleId:"craft-handmade",reason:"Separate the topics"},
  {layoutId:"hub-spoke",styleId:"technical-schematic",reason:"Group related ideas"},
];

async function approvedStudio(page: Page, pageCount = 1) {
  const writes = await mockStudio(page, "approved", pageCount);
  const preset = (id:string) => ({id,en:id,vi:id,instruction:id});
  const layouts = [{...preset("linear-progression"),variants:["process","timeline"].map(preset)},preset("bento-grid"),preset("hub-spoke")];
  const styles = guidedStyles;
  await page.route("**/capabilities", route => route.fulfill({json:{providerMode:"mock",imageGeneration:{available:true,providerMode:"mock",layouts,styles}}}));
  await page.goto(`/projects/${projectId}/artifacts/${artifactId}`);
  await page.getByRole("button",{name:"Review content first"}).click();
  return writes;
}

test("Guided designs use approved content and keep manual choices separate from the text", async ({page,context,baseURL}) => {
  await context.addCookies([{name:"infocraft_locale",value:"en",url:baseURL!}]);
  await page.route("**/planning/outlines/saved/suggest-designs", route => {
    const body = route.request().postDataJSON();
    expect(body).toEqual({baseWorkspaceVersion:3,contentHash:"saved-hash",locale:"en",catalogVersion:"guided-v1"});
    return route.fulfill({json:{...body,approvedOutlineId:"saved",recommendations}});
  });
  const writes = await approvedStudio(page);
  await expect(page.getByText("3 matching designs")).toBeVisible();
  for (const item of recommendations) await expect(page.getByText(item.reason)).toBeVisible();
  await page.getByText("Show each step").click();
  const variant = page.getByRole("combobox",{name:"Layout variant"});
  await expect(variant).toHaveValue("process");
  await expect(variant.locator("option[value=timeline]")).toHaveCount(0);
  await page.getByRole("combobox",{name:"Infographic layout"}).selectOption("bento-grid");
  await expect(variant).toHaveCount(0);
  await page.getByRole("button",{name:"Browse layouts and styles"}).click({timeout:3000});
  await expectSampleGrid(page, "Kick-off", guidedStyles.length);
  await page.getByLabel("Sample ratio").selectOption("9:16");
  await page.getByLabel("Sample layout").selectOption("hub-spoke");
  await page.getByRole("button",{name:"hub-spoke · technical-schematic",exact:true}).click();
  await expect(page.getByRole("combobox",{name:"Infographic layout"})).toHaveValue("hub-spoke");
  await expect(page.getByRole("button",{name:/Group related ideas/})).toHaveAttribute("aria-pressed","true");
  await expect(page.getByLabel("Sample ratio")).toHaveValue("9:16");
  await expect(page.getByRole("textbox",{name:/Text label/})).toHaveValue("Kick-off");
  expect(writes).toEqual(["suggest-designs"]);
});

test("Guided designs ignore an earlier approval arriving after a revised approval", async ({page,context,baseURL}) => {
  await context.addCookies([{name:"infocraft_locale",value:"en",url:baseURL!}]);
  let release!: () => void;
  const pending = new Promise<void>(resolve => {release = resolve;});
  await page.route("**/planning/outlines/*/suggest-designs", async route => {
    const request = route.request();
    const approvedOutlineId = request.url().split("/").at(-2);
    if (approvedOutlineId === "saved") await pending;
    return route.fulfill({json:{...request.postDataJSON(),approvedOutlineId,
      recommendations:approvedOutlineId === "saved" ? recommendations : recommendations.slice(1)}});
  });
  const writes = await approvedStudio(page);
  await expect.poll(() => writes).toEqual(["suggest-designs"]);
  await page.getByRole("textbox",{name:"Audience"}).fill("Coaches");
  await page.getByRole("button",{name:"Save draft"}).click();
  await page.getByRole("button",{name:"Approve outline"}).click();
  await page.getByRole("button",{name:"Confirm approval"}).click();
  await expect(page.getByText("2 matching designs")).toBeVisible();
  await page.getByText("Separate the topics").click();
  const old = page.waitForResponse("**/outlines/saved/suggest-designs");
  release();
  await (await old).finished();
  await expect(page.getByText("2 matching designs")).toBeVisible();
  await expect(page.getByRole("button",{name:/Separate the topics/})).toHaveAttribute("aria-pressed","true");
  expect(writes).toEqual(["suggest-designs","outline-drafts","approve","suggest-designs"]);
});

test("Guided designs keep manual selection through timeout, empty, stale and partial replies", async ({page,context,baseURL}) => {
  await page.setViewportSize({width:390,height:844});
  await context.addCookies([{name:"infocraft_locale",value:"en",url:baseURL!}]);
  let attempt = 0;
  let release!: () => void;
  const pending = new Promise<void>(resolve => {release = resolve;});
  await page.route("**/planning/outlines/saved/suggest-designs", async route => {
    const data = {...route.request().postDataJSON(),approvedOutlineId:"saved"};
    switch (++attempt) {
      case 1: return route.abort("timedout");
      case 2: return route.fulfill({json:{...data,recommendations:[]}});
      case 3: return route.fulfill({json:{...data,approvedOutlineId:"old",recommendations}});
      default:
        await pending;
        return route.fulfill({json:{...data,recommendations:[recommendations[0],recommendations[0],{...recommendations[1],variantId:"process"}]}});
    }
  });
  const writes = await approvedStudio(page);
  const retry = page.getByRole("button",{name:"Retry suggestions"});
  const layout = page.getByRole("combobox",{name:"Infographic layout"});
  await expect(retry).toBeVisible({timeout:5000});
  await layout.selectOption("hub-spoke");
  await retry.click();
  await expect(page.getByText("No matching designs. Choose a layout and style below.")).toBeVisible();
  await retry.click();
  await expect(page.getByText("Suggestions unavailable. Choose a layout and style below.")).toBeVisible();
  await retry.click();
  await expect.poll(() => attempt).toBe(4);
  await layout.selectOption("bento-grid");
  await page.getByRole("button",{name:/View all \(4\)/}).click();
  const gallery = page.getByRole("dialog");
  await gallery.getByRole("button",{name:"kawaii"}).click();
  await gallery.getByRole("button",{name:"Apply"}).click();
  release();
  await expect(page.getByText("1 matching design",{exact:true})).toBeVisible();
  await expect(layout).toHaveValue("bento-grid");
  await expect(page.getByRole("button",{name:"kawaii"})).toHaveAttribute("aria-pressed","true");
  await expect(page.getByText("Content approved",{exact:true})).toBeVisible();
  expect(writes).toEqual(Array(4).fill("suggest-designs"));
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
});

for (const width of [1366, 390]) test("Studio shares input and keeps Guided state at " + width, async ({page, context, baseURL}) => {
  await page.setViewportSize({width, height:844});
  await context.addCookies([{name:"infocraft_locale", value:"en", url:baseURL!}]);
  const writes = await mockStudio(page);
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
  await page.getByRole("button",{name:"Approve outline"}).click();
  const dialog = page.getByRole("dialog");
  await expect(dialog).toContainText("Edited line");
  await dialog.getByRole("checkbox").check();
  const approval = page.waitForRequest("**/outlines/saved/approve");
  await dialog.getByRole("button",{name:"Confirm approval"}).click();
  expect((await approval).postDataJSON()).toEqual({contentHash:"saved-hash",baseWorkspaceVersion:2,
    acknowledgments:["custom_content"],idempotencyKey:expect.any(String)});
  await expect(page.getByText("Content approved",{exact:true})).toBeVisible();
  await page.reload();
  await review.click();
  await expect(page.getByText("Content approved",{exact:true})).toBeVisible();
  await audience.fill("Fans");
  await expect(page.getByText("Content approved",{exact:true})).toHaveCount(0);
  await expect(page.getByRole("button",{name:"Approve outline"})).toBeDisabled();
  expect(writes.slice(8)).toEqual(["approve"]);
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width);
});

test("Cancel a split, then apply it and save the keyboard page order", async ({page,context,baseURL}) => {
  await context.addCookies([{name:"infocraft_locale",value:"en",url:baseURL!}]);
  const writes = await mockStudio(page, true);
  await page.goto(`/projects/${projectId}/artifacts/${artifactId}`);
  const review = page.getByRole("button",{name:"Review content first"});
  await review.click();
  await page.getByText("Adjust pages or add source material").click();
  const pages = page.getByRole("combobox",{name:"Pages"});
  const preview = page.getByRole("button",{name:"Preview",exact:true});
  const titles = page.getByRole("textbox",{name:"Image title"});
  await pages.selectOption("2");
  await preview.click();
  await expect(page.getByText("2. History")).toBeVisible();
  await page.getByRole("button",{name:"Cancel",exact:true}).click();
  await expect(titles).toHaveCount(1);
  await expect(page.getByRole("button",{name:"Save draft"})).toBeDisabled();

  await pages.selectOption("2");
  await preview.click();
  await page.getByRole("button",{name:"Apply to draft"}).click();
  await page.getByRole("button",{name:"Up History"}).press("Enter");
  await expect(titles.first()).toHaveValue("History");
  const request = page.waitForRequest("**/outline-drafts");
  const save = page.getByRole("button",{name:"Save draft"});
  await save.click();
  expect((await request).postDataJSON()).toMatchObject({
    parentOutlineId:"outline",baseWorkspaceVersion:1,
    content:{pages:[{id:"p2",sections:[{id:"s2"}]},{id:"p1",sections:[{id:"s1"}]}]},
  });
  await expect(save).toBeDisabled();
  await page.reload();
  await review.click();
  await expect(titles.first()).toHaveValue("History");
  await expect(titles.nth(1)).toHaveValue("Sport");
  await expect(page.getByRole("link",{name:"Page 2 · 1"})).toHaveAttribute("href","#section-s1");
  expect(writes).toEqual(["preview","preview","outline-drafts"]);
});

test("A missing fact follows its section while an unsourced note has a separate warning", async ({page,context,baseURL}) => {
  await context.addCookies([{name:"infocraft_locale",value:"en",url:baseURL!}]);
  await mockStudio(page, true);
  await page.goto(`/projects/${projectId}/artifacts/${artifactId}`);
  await page.getByRole("button",{name:"Review content first"}).click();
  await page.getByRole("button",{name:"Add image",exact:true}).click();
  const first = page.getByRole("article",{name:"Image 1"});
  const second = page.getByRole("article",{name:"Image 2"});
  await first.getByRole("textbox",{name:/Text label/}).first().fill("Opening");
  const warning = "Missing fact “Kick-off”";
  await expect(first.getByRole("alert").filter({hasText:warning})).toBeVisible();
  await first.getByRole("combobox",{name:/Move to image/}).first().press("ArrowDown");
  await expect(second.getByRole("alert").filter({hasText:warning})).toBeVisible();
  await expect(first.getByText(warning)).toHaveCount(0);
  await expect(page.getByRole("link",{name:"Page 2 · 2"})).toHaveAttribute("href","#section-s1");
  await page.getByRole("textbox",{name:/Must-keep notes/}).fill("Stadium");
  await expect(page.getByText("No evidence for “Stadium”")).toBeVisible();
  await expect(page.getByText("Missing required unit: Opening event")).toBeVisible();
  await second.getByRole("textbox",{name:/Text label/}).nth(1).fill("Kick-off");
  await expect(page.getByText(warning)).toHaveCount(0);
  await expect(page.getByText("No evidence for “Stadium”")).toBeVisible();
});


for (const { count, status } of [{ count: 1, status: 422 }, { count: 1, status: 202 }, { count: 2, status: 202 }]) {
  test(`Guided ${count === 1 ? "Single" : "Batch"} binds approved content and confirmed settings (${status})`, async ({page,context,baseURL}) => {
    await context.addCookies([{name:"infocraft_locale",value:"en",url:baseURL!}]);
    await page.route("**/planning/outlines/saved/suggest-designs", route =>
      route.fulfill({json:{...route.request().postDataJSON(),approvedOutlineId:"saved",recommendations}}));
    const requests:unknown[] = [];
    const writes = await approvedStudio(page, count);
    const action = count === 1 ? "Generate 1 image" : "Generate 2 images";
    const batchId = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa";
    const pages = ["Sport", "History"].slice(0, count).map((title, index) => ({
      pageId: "p" + (index + 1), title, index, state: "pending", outputArtifactId: "output-" + index,
      targetId: "page-image", baseRevision: 2, prompt: "sample", promptHash: "0".repeat(64),
      attempt: 0, maxAttempts: 3, application: "none", appliedRevision: null,
      idempotencyKey: null, imageJobId: null, assetId: null, error: null,
    }));
    await page.route("**/planning/generation-batches", async route => {
      const request = route.request().postDataJSON();
      requests.push(request);
      if (status === 422) return route.fulfill({status,json:{error:{code:"prompt_budget_exceeded",message:"Too long"}}});
      const batch = {...request, projectId, artifactId, id:batchId, status:"running", pages,
        createdAt:project.createdAt, updatedAt:project.updatedAt, compilerVersion:"test", styleId:"chalkboard"};
      await page.route("**/planning/generation-batches/" + batchId, get => get.fulfill({json:{batch}}));
      return route.fulfill({status,json:{batch}});
    });
    await page.getByText("Show each step").click();
    await page.getByRole("button",{name:action,exact:true}).click({timeout:5000});
    const dialog = page.getByRole("dialog");
    const settings = count === 1
      ? {aspectRatio:"3:2",resolution:"1k",quality:"high"}
      : {aspectRatio:"2:3",resolution:"1k",quality:"low"};
    if (count === 1) {
      await dialog.getByLabel("Aspect ratio").selectOption("3:2");
      await dialog.getByLabel("Quality").selectOption("high");
    } else {
      await expect(dialog.getByLabel("Aspect ratio")).toBeDisabled();
      await expect(dialog.getByLabel("Quality")).toBeDisabled();
    }
    await expect(dialog.getByText(count === 1 ? /1536x1024/ : /1024x1536/)).toBeVisible();
    await dialog.getByRole("button",{name:action}).click();
    if (status === 422) await expect(dialog.getByRole("alert")).toContainText("too much text");
    else {
      await expect(dialog).toBeHidden();
      await expect(page.getByText(["linear-progression","process",settings.aspectRatio,"1k",settings.quality].join(" / "))).toBeVisible();
      for (const item of pages) await expect(page.getByRole("heading", { name:item.title, exact:true, level:4 })).toBeVisible();
    }
    expect(writes).toEqual(["suggest-designs"]);
    expect(requests).toEqual([{approvedOutlineId:"saved",baseWorkspaceVersion:3,contentHash:"saved-hash",
      providerMode:"mock",idempotencyKey:expect.any(String),design:{layoutId:"linear-progression",variantId:"process",styleId:"chalkboard"},
      settings, imageBilling:{source:"platform"}}]);
  });
}

const clubPrompt = "Câu lạc bộ Real Madrid";
const club = {id:"club", text:clubPrompt, origin:"source", unitIds:["club"], preservedFactIds:[],
  evidence:[{sourceId:"source",quote:clubPrompt,start:0,end:clubPrompt.length}]};
const ai = {id:"ai", text:"Sân nhà tại Madrid", origin:"ai_enriched", unitIds:[], preservedFactIds:[]};
const briefRM = {audience:"Fans",goal:"guide",contentLanguage:"vi",detail:"standard",desiredPageCount:"auto",mustKeepNotes:[]};
function madridDraft(textLabels: object[]) {
  return {schemaVersion:"structured-v2",brief:briefRM,pagePlan:{budget:650,pageCount:1,reason:"One page"},
    pages:[{id:"p1",title:"Real Madrid",sections:[{id:"s1",heading:"",text:"",origin:"source",unitIds:["club"],preservedFactIds:[],textLabels}]}]};
}

async function madridStudio(page: Page, existing: boolean) {
  await mockStudio(page, existing, 1, clubPrompt);
  const scope = {projectId,artifactId};
  const refs = {...scope,analysisId:"analysis",sourceId:"source",briefId:"brief",directionId:null,directionSetId:null};
  const posts: string[] = [];
  page.on("request", request => {
    const path = new URL(request.url()).pathname;
    if (request.method() === "POST" && path.startsWith("/api/v1/")) posts.push(path.split("/").pop()!);
  });
  let sourceOnly = false;
  await page.route("**/planning/content-analysis-jobs", route => {
    sourceOnly = route.request().postDataJSON().sourceOnly;
    return route.fulfill({json:{job:{...scope,kind:"analysis",id:"analysis-job",baseWorkspaceVersion:0,status:"succeeded",result:{resourceType:"analysis",id:"analysis"}}}});
  });
  await page.route("**/planning/sources/source", route => route.fulfill({json:{source:{...scope,id:"source",text:clubPrompt}}}));
  await page.route("**/planning/briefs/brief", route => route.fulfill({json:{brief:{...scope,id:"brief",...briefRM}}}));
  await page.route("**/planning/analyses/analysis", route => route.fulfill({json:{analysis:{
    ...refs,id:"analysis",topic:clubPrompt,mainMessage:clubPrompt,contentInput:{prompt:clubPrompt,sourceId:null,sourceOnly},
    units:[{id:"club",text:clubPrompt,priority:"required",facts:[],evidence:club.evidence}],
    evaluation:{decision:sourceOnly?"source-only":"enrich",reason:"Short topic",brief:briefRM,
      origins:{topic:"prompt",mainMessage:"inferred",goal:"inferred",audience:"inferred",contentLanguage:"inferred"}},
  }}}));
  await page.route("**/planning/outlines/outline", route => route.fulfill({json:{issues:[],outline:{
    ...refs,id:"outline",status:"draft",contentHash:"reviewed",...madridDraft(sourceOnly?[club]:[club,ai]),
  }}}));
  await page.goto(`/projects/${projectId}/artifacts/${artifactId}`);
  await page.getByRole("button",{name:"Review content first"}).click();
  return posts;
}

test("RM-01 Auto labels removable AI copy while Source-only keeps the short source", async ({ page, context, baseURL }) => {
  await context.addCookies([{name:"infocraft_locale",value:"en",url:baseURL!}]);
  for (const sourceOnly of [false,true]) {
    const tab = sourceOnly ? await context.newPage() : page;
    const posts = await madridStudio(tab,false);
    if (sourceOnly) await tab.getByLabel("Use only the supplied information").check();
    const analysis = tab.waitForRequest("**/planning/content-analysis-jobs");
    await tab.getByRole("button",{name:/analy[sz]e content/i}).click();
    expect((await analysis).postDataJSON()).toMatchObject({prompt:clubPrompt,sourceOnly});
    const labels = tab.getByRole("textbox",{name:/Text label/});
    await expect(labels).toHaveCount(sourceOnly ? 1 : 2);
    if (!sourceOnly) {
      await expect(tab.getByRole("textbox",{name:/AI suggestion/})).toHaveValue(ai.text);
      await tab.getByRole("button",{name:"Remove label 2"}).click();
    }
    await expect(labels).toHaveCount(1);
    await expect(labels).toHaveValue(clubPrompt);
    expect(posts).toEqual(["content-analysis-jobs","outline-jobs"]);
  }
});

test("RM-06 Select the stadium only and save its source without duplicate or AI labels", async ({page,context,baseURL}) => {
  await context.addCookies([{name:"infocraft_locale",value:"en",url:baseURL!}]);
  const posts = await madridStudio(page,true);
  const stadium = {...club,id:"stadium",text:"Santiago Bernabéu",unitIds:["stadium"],
    evidence:[{sourceId:"extra",quote:"Santiago Bernabéu",start:0,end:17}]};
  const other = {...club,id:"other",text:"Áo trắng",unitIds:["other"],
    evidence:[{sourceId:"extra",quote:"Áo trắng",start:19,end:27}]};
  const text = [stadium.text,other.text,clubPrompt].join(". ");
  const supplement = {sourceId:"extra",selectedUnitIds:["stadium"]};
  const selectedPreview = Promise.withResolvers<void>();
  await page.route("**/planning/sources", route => {
    expect(route.request().postDataJSON().text).toBe(text);
    return route.fulfill({json:{source:{projectId,artifactId,id:"extra",text}}});
  });
  await page.route("**/planning/outlines/outline/preview", async route => {
    const body = route.request().postDataJSON();
    const selected = body.selectedUnitIds.length > 0;
    if (selected) {
      expect(body).toEqual({pageCount:1,...supplement});
      await selectedPreview.promise;
    }
    return route.fulfill({json:{issues:[],suggestions:[stadium,other],duplicates:[clubPrompt],
      content:selected ? {...madridDraft([club,stadium]),supplement} : madridDraft([club,ai])}});
  });
  await page.getByText("Adjust pages or add source material").click();
  await page.getByLabel(/Additional source/).fill(text);
  await page.getByRole("button",{name:"Preview",exact:true}).click();
  await expect(page.getByText(/Skipped duplicate.*Real Madrid/)).toBeVisible();
  await expect(page.getByRole("checkbox",{name:/Câu lạc bộ/})).toHaveCount(0);
  const stadiumOption = page.getByRole("checkbox",{name:/Santiago Bernabéu/});
  const previewRequested = page.waitForRequest("**/planning/outlines/outline/preview");
  try {
    await stadiumOption.click();
    await previewRequested;
    await expect(stadiumOption).not.toBeChecked();
  } finally {
    selectedPreview.resolve();
  }
  await expect(stadiumOption).toBeChecked();
  await expect(page.getByText(/replaces AI suggestion.*Sân nhà/)).toBeVisible();
  await expect(page.getByRole("checkbox",{name:/Áo trắng/})).not.toBeChecked();
  await page.getByRole("button",{name:"Apply to draft"}).click();
  const saved = page.waitForRequest("**/planning/outline-drafts");
  await page.getByRole("button",{name:"Save draft"}).click();
  const content = (await saved).postDataJSON().content;
  expect(content.supplement).toEqual(supplement);
  expect(content.pages).toEqual([expect.objectContaining({sections:[expect.objectContaining({textLabels:[club,stadium]})]})]);
  expect(posts).toEqual(["sources","preview","preview","outline-drafts"]);
});
