const fs=require('node:fs'),path=require('node:path'),assert=require('node:assert/strict')
const root=path.resolve(__dirname,'../../output/quality')
const cases=require('./cases.json'),rubric=require('./rubric.json'),reviews=require('./review.json')
const read=f=>fs.readFileSync(path.join(root,f),'utf8')
const json=f=>JSON.parse(read(f))
const write=(f,d)=>fs.writeFileSync(path.join(root,f),d)
const criteria=Object.keys(rubric.criteria),weights=Object.values(rubric.criteria)
const score=s=>s.reduce((sum,v,i)=>sum+v*weights[i],0)/100
const paired=reviews.filter(x=>x.A)
const average=(k)=>+(paired.reduce((s,c)=>s+score(c[k]),0)/paired.length).toFixed(4)
const charges=[],audit={},calls=[]
for(const r of ['A','B','C','D']){
 for(const c of fs.readdirSync(path.join(root,r))){
 const key=r+'/'+c
 if(r==='A'||r==='B'){
 const v=json(key+'/analysis.json')
 assert.equal(v.calls,1)
 calls.push({key,calls:v.calls,model:v.model,ms:v.ms,revision:v.revision})
 }
 if(!fs.existsSync(path.join(root,key,'/receipt.json')))continue
 const p=json(key+'/receipt.json')
 assert(p.done&&p.price===50&&p.model==='gpt-image-2'&&p.quality==='low')
 assert.deepEqual(p.actual,[2560,1440])
 assert(fs.existsSync(path.join(root,key,'original.png')))
 assert.equal(json('reservations/'+p.slot+'.json').id,p.id)
 const prompt=read(key+'/prompt.txt')
 if(r==='C'){
 assert.equal(prompt.split('## TEXT LABELS')[1],read('A/'+c+'/prompt.txt').split('## TEXT LABELS')[1])
 assert.deepEqual(json(key+'/selection.json'),json('A/'+c+'/selection.json'))
 }
 if(r==='D'&&c.startsWith('C01'))assert.equal(prompt,read('B/C01/prompt.txt'))
 const plan=json(key+'/plan.json')
 const a=json(key+'/audit.json')
 audit[key]={layout:plan.selected.layoutId,style:plan.selected.styleId,level:plan.selected.reading.level,
  read:a.reading,alerts:a.warnings.length,fields:a.fields}
 charges.push({key,model:p.model,quality:p.quality,size:p.size,price:p.price,tokens:p.tokens,slot:p.slot})
 }
}
assert.equal(charges.length,23)
assert.equal(new Set(charges.map(c=>c.slot)).size,charges.length)
assert.equal(fs.readdirSync(path.join(root,'reservations')).length,charges.length)
assert.equal(calls.length,14)
const spent=charges.reduce((s,c)=>s+c.price,0)
const data={cases,reviews,rubric,audit,spent,budget:4000,old:average('A'),now:average('B'),scores:reviews.map(r=>({A:r.A&&score(r.A),B:score(r.B)}))}
write('data.js','const qa='+JSON.stringify(data,null,2))
write('cost.json',JSON.stringify({spent,calls,charges},null,2))
write('index.html',fs.readFileSync(path.join(__dirname,'report.html')))
console.log(calls.length,'single-call analyses /',charges.length,'receipts /',spent,'VND',data.old,data.now,data.scores)
