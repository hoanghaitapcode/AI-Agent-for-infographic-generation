// Against an opt-in, isolated Studio + PostgreSQL test stack. All image calls must be mock.
const {chromium} = require('../../frontend/node_modules/playwright')
const {randomUUID} = require('node:crypto')
const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')
const baseURL=process.env.STUDIO_TEST_URL
if(!/^http:\/\/(127\.0\.0\.1|localhost):\d+$/.test(baseURL)) throw Error('Set STUDIO_TEST_URL to an isolated loopback Studio')
const dst=path.resolve(__dirname,'../../output/quality/content-only/Evidence/ui')
fs.mkdirSync(dst,{recursive:true})
async function run(mode){
 const direct=mode!=='topic'
 const browser=await chromium.launch({channel:'chrome',headless:true})
 const page=await browser.newPage({baseURL,viewport:{width:1440,height:960},reducedMotion:'reduce'})
 page.setDefaultTimeout(45000)
 const capture=async name=>page.screenshot({path:path.join(dst,mode+'-'+name+'.png'),animations:'disabled'})
 const post=async(endpoint,data)=>{
   const res=await page.request.post('/api/v1/'+endpoint,{data,headers:{Origin:baseURL}})
   assert(res.ok(),endpoint+' '+res.status())
   return res.json()
 }
 try{
   const status=await page.request.get('/api/v1/capabilities')
   if(status.ok()) assert.equal((await status.json()).providerMode,'mock')
   await post('auth/register',{email:randomUUID()+'@example.com',password:'Tmp!'+randomUUID(),displayName:'Studio QA'})
   assert.equal((await (await page.request.get('/api/v1/capabilities')).json()).providerMode,'mock')
   const pid=(await post('projects',{name:'Kiểm tra Studio'})).project.id
   const aid=(await post('projects/'+pid+'/artifacts',{name:'Software Engineer'})).artifact.id
   const route='/projects/'+pid+'/artifacts/'+aid
   const calls=[]
   page.on('request',r=>{
    const url=new URL(r.url()).pathname
    if(url.includes(route+'/')&&r.method()==='POST')calls.push({url:url.split(route)[1],data:r.postDataJSON()})
   })
   page.on('pageerror',e=>console.error(e.message.slice(0,120)))
   await page.goto(route)
   const btn=name=>page.getByRole('button',{name}).first()
   const id=name=>page.getByTestId(name).first()
   await btn(/Duyệt nội dung trước|Review content first/).click()
   const copy='Kỹ sư phần mềm\nCông cụ:\n- Git\n- Docker\nMôi trường:\n- Startup'
   await page.locator('#generation-prompt').fill(mode==='manual'?copy:'Software Engineer')
   const audience='Học sinh THPT', goal='Tìm hiểu nghề qua công việc thực tế'
   await page.getByLabel(/Đối tượng hướng tới|Target audience/).fill(audience)
   await page.getByLabel(/Mục tiêu truyền tải|Communication goal/).fill(goal)
   if(mode==='source'){
    await page.getByLabel(/Văn bản nguồn|Source text/).fill(copy)
    await page.getByLabel(/Chỉ dùng trích đoạn|Only allow verbatim/).check()
   }
   const action=btn(mode==='source'?/Dùng nguyên văn nguồn|Use source directly/:direct?/Dùng nội dung này|Use this content/:/Tạo bản nháp|Create draft/)
   await action.waitFor()
   await page.evaluate(()=>document.fonts.ready)
   await page.locator('#generation-prompt').evaluate(e=>{e.scrollTop=0})
   await page.evaluate(()=>window.scrollTo(0,0))
   await capture('01-brief')
   await action.click()
   await id('design-plan').waitFor()
   assert.equal(calls.filter(c=>c.url==='/content/approve').length,0)
   assert.equal(await id('content-audience').inputValue(),audience)
   assert.equal(await id('content-goal').inputValue(),goal)
   await capture('02-review')
   if(mode!=='source'){
     await id('content-title').fill('Kỹ sư phần mềm 70%')
     await id('quantity-warning').waitFor()
     assert.match(await id('quantity-warning').innerText(),/70%/)
     await capture('02-warning')
   }
   const edited=mode==='source'?'Kỹ sư phần mềm':mode==='topic'?'Kỹ sư phần mềm 70%':'Kỹ sư phần mềm.'
   await id('content-title').fill(edited)
   await id('content-saved').waitFor()
   if(mode==='manual')await id('quantity-warning').waitFor({state:'hidden'})
   await id('design-plan').waitFor()
   await btn(/Xem thiết kế|View design/).click()
   await id('design-plan').click()
   await page.locator('[data-testid="design-plan"][aria-pressed="true"]').first().waitFor()
   await id('design-plan').evaluate(e=>e.scrollIntoView({block:'center'}))
   await capture('03-design')
   await page.setViewportSize({width:390,height:844})
   await btn(/Xem trước|Preview/).click()
   await page.getByRole('dialog').getByText(edited).first().waitFor()
   assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth))
   await capture('04-mobile')
   await page.keyboard.press('Escape')
   await page.setViewportSize({width:1440,height:960})
   await id('content-generate').click()
   await btn(/Xem prompt gửi model|View model prompt/).click()
   const prompt=await id('content-compiled').innerText()
   const labels=JSON.parse(prompt.split('## TEXT LABELS\n').at(-1))
   assert.equal(labels.title,edited)
   const one=s=>{const matches=calls.filter(c=>c.url===s);assert.equal(matches.length,1,s);return matches[0].data}
   const brief=one(direct?'/content/import':'/content/analyze').input
   assert.equal(brief.audience,audience)
   assert.equal(brief.goal,goal)
   assert.equal(calls.filter(c=>c.url===(direct?'/content/analyze':'/content/import')).length,0)
   if(direct){
    assert.deepEqual(labels.sections.flatMap(s=>s.textLabels??[]),['Git','Docker','Startup'])
    assert(!prompt.includes('Software Engineer'))
   }
   const approval=one('/content/approve')
   const request=one('/images/generate')
   assert.equal(request.contentMode,'guided')
   assert.equal(request.contentVersion,approval.version+1)
   assert(request.layoutId && prompt.includes('Layout: '+request.layoutId))
   assert(request.styleId && prompt.includes('Style: '+request.styleId))
   await page.evaluate(()=>window.scrollTo(0,0))
   await capture('05-result')
   const trace={mode:'mock',requests:calls.map(c=>c.url),title:labels.title,layout:request.layoutId,style:request.styleId,version:request.contentVersion}
   fs.writeFileSync(path.join(dst,mode+'-trace.json'),JSON.stringify(trace,null,2))
   console.log(trace)
 } catch(e) {
   await capture('diagnostic')
   throw e
 } finally {await browser.close()}
}
run('topic').then(()=>run('manual')).then(()=>run('source')).catch(e=>{console.error(e.message.slice(0,600),e.stack.split('\n').filter(s=>s.includes('s-studio.cjs')).slice(-2));process.exitCode=1})
