const {chromium} = require('../../frontend/node_modules/@playwright/test')
const fs = require('node:fs')
const {fileURLToPath,pathToFileURL} = require('node:url')
const assert = require('node:assert/strict')
;(async()=>{
 const browser = await chromium.launch({channel:'chrome',headless:true})
 try {
 const page = await browser.newPage()
 const base = 'output/quality/simplified/'
 await page.goto(pathToFileURL(base+'index.html').href)
 for(const width of [1460,390]){
  await page.setViewportSize({width,height:980})
  const article=page.locator('article')
  assert.equal(await article.count(),10)
  const links=await page.locator('a').evaluateAll(nodes=>nodes.map(a=>a.href))
  for (const url of links) assert(fs.existsSync(fileURLToPath(url)),url)
  await page.evaluate(()=>Promise.all(Array.from(document.images,img=>img.decode())))
  assert.equal(await page.locator('img').count(),27)
  await article.first().screenshot({path:base+'compare-'+width+'.png'})
  if(width===1460)for (let i=1;i<10;i++) {
    const id=await article.nth(i).getAttribute('id')
    assert(/^[CH]0[1-7]$/.test(id))
    await article.nth(i).screenshot({path:base+'compare-'+id+'.png'})
  }
  await page.evaluate(()=>document.querySelectorAll('details').forEach(d=>d.open=true))
  assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth),width)
  await page.evaluate(()=>document.querySelectorAll('details').forEach(d=>d.open=false))
  console.log({width,links:links.length})
 }
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exitCode=1})
