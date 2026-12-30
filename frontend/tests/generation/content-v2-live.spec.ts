import { test, expect, type Page } from "@playwright/test";
import { randomUUID } from "node:crypto";

// Real Next rewrite, Go API, isolated PostgreSQL and mock providers. No route interception.
test.skip(process.env.CONTENT_V2_E2E !== "1", "Requires isolated local services");
async function setup(page:Page,baseURL?:string) {
  if (!baseURL || !/^http:\/\/(localhost|127\.0\.0\.1):\d+$/.test(baseURL)) throw Error("Local fixture only");
  const post = async (path:string, data:object) => {
    const res = await page.request.post("/api/v1/"+path, {data,headers:{Origin:baseURL}});
    expect(res.ok(), path+" "+res.status()).toBeTruthy();
    return res.json();
  };
  const user = {email:randomUUID()+"@example.com", password:"Test!"+randomUUID(), displayName:"Studio QA"};
  await post("auth/register",user);
  const caps = await page.request.get("/api/v1/capabilities");
  expect((await caps.json()).providerMode).toBe("mock");
  const pid = (await post("projects",{name:"Content QA"})).project.id;
  const aid = (await post("projects/"+pid+"/artifacts",{name:"Content QA"})).artifact.id;
  const path = "/projects/"+pid+"/artifacts/"+aid;
  return path;
}

test("Guided | fresh artifact loads an empty draft and reopens edits without new analysis", async ({ page, baseURL }) => {
  const path = await setup(page, baseURL);
  const analyses: string[] = [];
  page.on("request", request => {
    if (request.url().endsWith("/content/analyze")) analyses.push(request.method());
  });
  await page.goto(path);
  const guided = page.getByRole("button", { name: /Duyệt nội dung trước|Review content first/i });
  const initial = page.waitForResponse(response => response.url().endsWith("/content") && response.request().method() === "GET");
  await guided.click();
  const response = await initial;
  expect(response.status()).toBe(200);
  expect(await response.json()).toMatchObject({ version: 0, approved: false });
  await page.locator("#generation-prompt").fill("Mô tả về đội bóng Real Madrid");
  await page.getByLabel(/Đối tượng hướng tới|Target audience/i).fill("Công chúng");
  await page.getByLabel(/Mục tiêu truyền tải|Communication goal/i).fill("Đăng bài trên Facebook");
  await page.getByLabel(/Mức chi tiết cho AI|AI detail level/i).selectOption("detailed");
  await expect(page.getByRole("button", { name: /Dùng nội dung này|Use this content/i })).toBeEnabled();
  expect(analyses).toHaveLength(0);
  await page.getByRole("button", { name: /Tạo bản nháp với AI|Create draft with AI/i }).click();
  const title = page.getByTestId("content-title");
  await title.fill("Real Madrid cho người mới xem bóng đá");
  await expect(page.getByTestId("content-saved")).toBeVisible();
  await page.reload();
  await guided.click();
  await page.getByRole("button", { name: /Mở lại bản nháp|Reopen draft/i }).click();
  await expect(title).toHaveValue("Real Madrid cho người mới xem bóng đá");
  const approval = page.waitForResponse(response => response.url().endsWith("/content/approve"));
  const generation = page.waitForRequest(request => request.url().endsWith("/images/generate"));
  await page.getByTestId("content-generate").click();
  const snapshot = await (await approval).json();
  expect(snapshot.approved).toBe(true);
  expect((await generation).postDataJSON()).toMatchObject({ contentMode: "guided", contentVersion: snapshot.version });
  await expect(page.getByTestId("approved-copy")).toContainText("Real Madrid cho người mới xem bóng đá");
  expect(analyses).toEqual(["POST"]);
});

test("API | source, cache, approval, stale tab and isolation",async({page,baseURL,browser})=>{
  const path='/api/v1'+await setup(page,baseURL)+'/content';
  const headers={Origin:baseURL!};
  const input={prompt:"Skills",source:"API design",language:"en",sourceOnly:true};
  const post=(suffix:string,data:object)=>page.request.post(path+suffix,{headers,data});
  const analyzed=await post('/analyze',{input,version:0});
  expect(analyzed.status(),await analyzed.text()).toBe(200);
  const {version,draft}=await analyzed.json();
  const saved=await page.request.put(path,{headers,data:{version,draft:{...draft,title:"API"}}});
  expect(saved.ok()).toBeTruthy();
  const reopened=await post('/analyze',{input,version:version+1});
  expect((await reopened.json()).draft.title).toBe("API");
  expect((await post('/approve',{version,draft})).status()).toBe(409);
  expect((await post('/approve',{version:version+1,draft:{...draft,title:"invented"}})).status()).toBe(422);
  const approved=await post('/approve',{version:version+1,draft:{...draft,sections:[]}});
  const confirmed = await approved.json();
  expect(confirmed.approved).toBe(true);
  const changed = await page.request.put(path,{headers,data:{version:confirmed.version,draft}});
  const current = await changed.json();
  expect((await post("/plans",{version:confirmed.version})).status()).toBe(409);
  expect((await post("/plans",{version:current.version})).status()).toBe(409);
  expect(current.approved).toBe(false);
  for (const contentVersion of [confirmed.version,current.version]) {
    const rejected=await page.request.post(path.replace(/content$/, "images/generate"),{headers,data:{
      targetId:"image",baseRevision:1,prompt:input.prompt,contentMode:"guided",contentVersion,
    }});
    expect(rejected.status()).toBe(409);
    expect(await rejected.text()).toContain("content_changed");
  }
  const other=await browser.newPage({baseURL});
  try {
    await setup(other,baseURL);
    expect((await other.request.get(path)).status()).toBe(404);
  } finally {await other.close()}
});

test("content-first | edit, persist, approve, generate and download", async ({page,baseURL}) => {
  test.setTimeout(100_000);
  const path=await setup(page,baseURL);
  const calls:string[]=[];
  page.on("request",r=>{if(r.method()==="POST")calls.push(new URL(r.url()).pathname.split("/").pop()!)});
  await page.goto(path);
  const button=(name:RegExp)=>page.getByRole("button",{name}).first();
  await button(/Duyệt nội dung trước|Review content first/i).click({timeout:15000});
  await page.locator("#generation-prompt").fill("Software engineer");
  await page.getByLabel(/Mức chi tiết|Detail level/i).selectOption("brief");
  await page.getByRole("combobox").filter({has:page.locator('option[value="9:16"]')}).selectOption("9:16");
  const analysis=page.waitForResponse(r=>r.url().endsWith("/content/analyze"));
  await button(/Tạo bản nháp|Create draft/i).click();
  expect((await (await analysis).json()).targetCharacters).toBe(378);
  const title=page.getByTestId("content-title");
  await expect(title).toBeVisible();
  await title.fill("Kỹ sư phần mềm");
  await page.getByTestId("content-label").first().fill("Thiết kế API");
  const second=page.getByTestId("content-label").nth(1);
  const excluded=await second.inputValue();
  await page.getByTestId("content-include").nth(1).uncheck();
  await expect(page.getByTestId("content-saved")).toBeVisible();
  await page.reload();
  await button(/Duyệt nội dung trước|Review content first/i).click();
  await button(/Mở lại bản nháp|Reopen draft/i).click();
  await expect(title).toHaveValue("Kỹ sư phần mềm");
  await expect(page.getByTestId("content-include").nth(1)).not.toBeChecked();
  await button(/Duyệt & chọn thiết kế|Approve & choose design/i).click();
  await button(/Sửa nội dung|Edit content/i).click();
  await page.getByTestId("content-subtitle").fill("Từ yêu cầu đến triển khai");
  await expect(page.getByTestId("content-saved")).toBeVisible();
  await button(/Duyệt & chọn thiết kế|Approve & choose design/i).click();
  const cards = page.getByTestId("design-plan");
  await expect(cards).toHaveCount(3);
  await cards.first().click();
  await expect(cards.first()).toHaveAttribute("aria-pressed","true");
  await expect(cards).toHaveCount(1);
  await expect(page.locator("#generation-aspect-ratio")).toHaveValue("9:16");
  await page.locator("#generation-aspect-ratio").selectOption("16:9");
  await page.getByLabel(/Bố cục infographic|Infographic layout/i).first().selectOption("bento-grid");
  await page.getByTestId("content-generate").click();
  const download=page.locator("a[download]").first();
  await expect(download).toBeVisible({timeout:40000});
  const approved=page.getByTestId("approved-copy");
  await expect(approved).toBeVisible();
  await approved.locator("summary").focus();
  await page.keyboard.press("Enter");
  await expect(approved).toContainText("Thiết kế API");
  await expect(approved).not.toContainText(excluded);
  await expect(approved).not.toContainText("VISUAL IDENTITY");
  const [file]=await Promise.all([page.waitForEvent("download"),download.click()]);
  expect(await file.failure()).toBeNull();
  await button(/Xem prompt gửi model|View model prompt/i).click();
  const prompt=page.getByTestId("content-compiled");
  await expect(prompt).toContainText("Thiết kế API");
  await expect(prompt).toContainText("Từ yêu cầu đến triển khai");
  await expect(prompt).toContainText("Canvas: 16:9");
  await expect(prompt).toContainText("Layout: bento-grid");
  await expect(prompt).toContainText("Composition plan");
  await expect(prompt).not.toContainText("CTA or summary in prominent cell");
  await expect(prompt).not.toContainText("Minimal text, maximum visual");
  await expect(prompt).toContainText("Grid of rectangular cells");
  await expect(prompt).toContainText("VISUAL IDENTITY");
  await expect(prompt).not.toContainText("shrink illustrations");
  expect(calls.filter(x=>["enhance-prompt","suggest-designs","suggest-layouts"].includes(x))).toHaveLength(0);
  await expect(prompt).not.toContainText(excluded);
  expect(calls.filter(x=>x==="analyze")).toHaveLength(1);
  expect(calls.filter(x=>x==="generate")).toHaveLength(1);
});

test("Review | long draft keeps the preview and approval accessible on desktop and mobile", async ({page,baseURL})=>{
  const route = await setup(page,baseURL);
  const path = "/api/v1"+route+"/content";
  const headers = {Origin:baseURL!};
  const input = {prompt:"Software engineer",language:"vi",source:"",sourceOnly:false};
  const res = await page.request.post(path+"/analyze",{headers,data:{input,version:0}});
  const {draft,version} = await res.json();
  const sections = Array.from({length:5},(_,i)=>({
    heading:"Group "+(i+1), kind:"list", visual:"",
    items:Array.from({length:4},(_,j)=>({label:"Item "+i+"-"+j,description:"An editable description",origin:"ai",quote:""}))
  }));
  const saved = await page.request.put(path,{headers,data:{version,draft:{...draft,sections}}});
  expect(saved.status()).toBe(200);
  await page.setViewportSize({width:1440,height:800});
  await page.goto(route);
  const button = (name:RegExp)=>page.getByRole("button",{name}).first();
  await button(/Duyệt nội dung trước|Review content first/i).click();
  await button(/Mở lại bản nháp|Reopen draft/i).click();
  const group = button(/Group 5/);
  await expect(page.getByTestId("copy-density")).toBeVisible();
  await expect(group).toHaveAttribute("aria-expanded","false");
  await group.click();
  await expect(group).toHaveAttribute("aria-expanded","true");
  await expect(button(/Group 1/)).toHaveAttribute("aria-expanded","false");
  const approve = button(/Duyệt & chọn thiết kế|Approve & choose design/i);
  const preview = page.getByTestId("content-preview").first();
  await page.evaluate(()=>window.scrollTo(0,document.body.scrollHeight));
  await expect(preview).toBeInViewport();
  await expect(approve).toBeInViewport();
  const last = page.getByTestId("content-include").last();
  await last.uncheck();
  await expect(preview).not.toContainText("Item 4-3");
  await expect(approve).toBeEnabled();
  await button(/Thêm nhóm|Add group/i).click();
  const heading = page.getByRole("textbox", {name:/Tên nhóm|Heading/i});
  await expect(heading).toBeFocused();
  await heading.fill("Notes");
  await expect(preview).toContainText("Notes");
  await expect(approve).toBeEnabled();
  await page.evaluate(()=>window.scrollTo(0,document.body.scrollHeight));
  await page.setViewportSize({width:390,height:844});
  const open = button(/Xem trước|Preview/i);
  await expect(open).toBeInViewport();
  await open.click();
  const modal = page.getByRole("dialog");
  await expect(modal).toContainText("Notes");
  await expect(modal).toContainText("Item 4-2");
  await expect(modal).not.toContainText("Item 4-3");
  await page.keyboard.press("Escape");
  await expect(modal).toBeHidden();
  await expect(open).toBeFocused();
  await expect(approve).toBeInViewport();
  expect(await page.evaluate(()=>document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
});

test("Quick | original brief reaches image job without analysis", async ({page,baseURL})=>{
  const path=await setup(page,baseURL);
  const calls:string[]=[];
  page.on("request",r=>{if(r.method()==="POST")calls.push(new URL(r.url()).pathname.split("/").pop()!)});
  await page.goto(path);
  const brief="Explain the lifecycle of a pull request";
  await page.locator("#generation-prompt").fill(brief);
  await page.getByTestId("content-generate").click();
  await page.getByRole("button",{name:/Xem prompt gửi model|View model prompt/i}).click();
  await expect(page.getByTestId("content-compiled")).toContainText(brief);
  expect(calls.filter(x=>["analyze","enhance-prompt","suggest-designs","suggest-layouts"].includes(x))).toHaveLength(0);
  expect(calls.filter(x=>x==="generate")).toHaveLength(1);
});

test("Source only | reject invented title, approve just the title on mobile",async({page,baseURL})=>{
  const path=await setup(page,baseURL);
  await page.setViewportSize({width:390,height:844});
  await page.goto(path);
  const button=(name:RegExp)=>page.getByRole("button",{name}).first();
  await button(/Duyệt nội dung trước|Review content first/i).click();
  await page.getByLabel(/Văn bản nguồn|Source text/i).fill("API design for teams");
  await page.getByLabel(/Chỉ trích nguyên văn|Use only verbatim/i).check();
  await button(/Tạo bản nháp|Create draft/i).click();
  const title=page.getByTestId("content-title");
  await title.fill("Invented");
  await expect(page.getByText(/Kiểm tra tiêu đề|Check title/i)).toBeVisible();
  await title.fill("API design");
  await page.getByLabel(/Dùng nhóm|Include group/i).first().uncheck();
  await expect(page.getByTestId("content-saved")).toBeVisible();
  await expect(page.getByTestId("content-generate")).toHaveCount(0);
  await button(/Duyệt & chọn thiết kế|Approve & choose design/i).click();
  await page.getByTestId("content-generate").click();
  await button(/Xem prompt gửi model|View model prompt/i).click();
  const prompt=page.getByTestId("content-compiled");
  await expect(prompt).toContainText("API design");
  await expect(prompt).not.toContainText("for teams");
  await expect(prompt).not.toContainText("Invented");
});
