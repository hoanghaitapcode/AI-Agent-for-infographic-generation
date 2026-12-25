const fs=require('node:fs')
const path=require("node:path")
function recipes(folder){
 const dir=path.join(__dirname,'../../backend/internal/layouts',folder)
 return fs.readdirSync(dir).filter(f=>f.endsWith('.md')).map(f=>{
 const text=fs.readFileSync(path.join(dir,f),'utf8').replaceAll('\r','')
 const meta=JSON.parse(text.split('---\n')[1])
 const guided=!!meta.planner.identity||text.includes('## Guided Structure')
 return {...meta,guided,review:guided?'guided':'default',recommendations:[...text.split('## Recommended Pairings').at(-1).matchAll(/^- `([\w-]+)`/gm)].map(m=>m[1])}
 })
}
const layouts=recipes('references'),styles=recipes('styles')
const levels={}
for(const l of layouts)for(const s of styles){
 const level=l.planner.compatibility?.[s.id]??(s.recommendedLayout===l.id||l.recommendations.includes(s.id)?'excellent':s.planner.shapes.split(' ').includes(l.planner.shape)?'good':'neutral')
 levels[level]=(levels[level]||0)+1
}
console.log(JSON.stringify({layouts:layouts.map(({id,review})=>({id,review})),styles:styles.map(({id,review})=>({id,review})),levels},null,2))
