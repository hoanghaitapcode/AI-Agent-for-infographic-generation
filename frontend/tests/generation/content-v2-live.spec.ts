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
  const pid = (await post("projects",{name:"Content QA"})).project.id;
  const aid = (await post("projects/"+pid+"/artifacts",{name:"Content QA"})).artifact.id;
  const path = "/projects/"+pid+"/artifacts/"+aid;
  return path;
}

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
  expect((await approved.json()).approved).toBe(true);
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
  await button(/Tạo bản nháp|Create draft/i).click();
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
  await page.getByTestId("content-generate").click();
  const download=page.locator("a[download]").first();
  await expect(download).toBeVisible({timeout:40000});
  const [file]=await Promise.all([page.waitForEvent("download"),download.click()]);
  expect(await file.failure()).toBeNull();
  await button(/Xem prompt gửi model|View model prompt/i).click();
  const prompt=page.getByTestId("content-compiled");
  await expect(prompt).toContainText("Thiết kế API");
  await expect(prompt).not.toContainText(excluded);
  expect(calls.filter(x=>x==="analyze")).toHaveLength(1);
  expect(calls.filter(x=>x==="generate")).toHaveLength(1);
});
