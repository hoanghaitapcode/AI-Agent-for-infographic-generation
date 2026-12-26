const fs = require('node:fs')
const path = require('node:path')
const crypto = require('node:crypto')
const { setTimeout: wait } = require('node:timers/promises')
const root = path.resolve(__dirname,'../../output/quality')
const config = {model:'gpt-image-2',size:'2560x1440',quality:'low',n:1,background:'opaque'}
const price=50, maxSpend=4000
const p4=run=>['F','G','J','K','L','M','N'].includes(run)
const p5=run=>['P5','Release','Final','Availability','Brief','Direction'].includes(run)
const simplified=run=>['SLocked','SBase','SNew','SHold','SExtra','SRecover','SBaseRecover','SFinal','SFinalH','SAgain','SAgainH','SContext'].includes(run)
const output=run=>run==='Brief20'?path.join(root,'content-only'):simplified(run)?path.join(root,'simplified'):p5(run)?path.join(root,'p5'):p4(run)?path.join(root,'p4'):root
const caseLists={SFinalH:'simplified',SAgainH:'simplified',SBase:'simplified',SHold:'simplified',SExtra:'simplified',SBaseRecover:'simplified',F:'transfer',M:'roles',N:'regression'}
const namesFor=run=>run==='SContext'?['B01-R','B04-R','B05-R','B08-R']:run==='Brief20'?require('./brief40.json').flatMap(c=>[c.id+'-T',c.id+'-B']):run==='SLocked'?['C04','C05','H03']:require('./'+(caseLists[run]??'cases')+'.json').map(c=>c.id)
function preflight(p, prompt){
 const rates=Object.values(p.prompt_tokens_per_char||{})
 const tier=p.tiers?.filter(x=>x.size===config.size&&x.quality===config.quality)
 if(!rates.length||rates.some(x=>!Number.isFinite(x)||x<=0)||!Number.isFinite(p.prompt_free_tokens)||
    p.currency!=='VND'||!p.model_pricing||p.model_pricing[config.model]||tier?.length!==1||tier[0].price_vnd!==price) throw Error('Unconfirmed tariff')
 const tokens=Math.ceil([...prompt].reduce((n,c)=>n+(c.charCodeAt(0)<128?p.prompt_tokens_per_char.ascii:Math.max(...rates)),0))
 if(!(tokens<=p.prompt_free_tokens))throw Error('Unconfirmed free prompt '+tokens)
 return tokens
}
function reserve(root,name,id){
 const run=name.split("/")[0]
 const limit=run==='Brief20'?1000:simplified(run)?1200:p5(run)?1650:p4(run)?3000:maxSpend
 const dir=path.join(root,'reservations')
 fs.mkdirSync(dir,{recursive:true})
 // One exclusive slot per possible charge, even across parallel workers or ambiguous timeouts.
 for(let i=1;i<=limit/price;i++){
  try{fs.writeFileSync(path.join(dir,i+'.json'),JSON.stringify({name,id,price}),{flag:'wx'});return i}
  catch(e){if(e.code!=='EEXIST')throw e}
 }
 throw Error('Budget exhausted')
}
async function api(endpoint,post){
 const headers={}
 if(endpoint!=='/pricing'){
 const token=process.env.GPTI2_API_KEY
 if(!token)throw Error('missing credential')
 headers.Authorization='Bearer '+token
 }
 if(post)Object.assign(headers,{'Content-Type':'application/json','Idempotency-Key':post.id})
 const res=await fetch('https://gpti2.store/v1'+endpoint,{method:post?'POST':'GET',headers,redirect:'error',signal:AbortSignal.timeout(60000),body:post&&JSON.stringify(post.body)})
 if(!res.ok)throw Error('HTTP '+res.status)
 return res.json()
}
async function render(run,name,live,request=api,base=output(run)){
 if(run!=='Brief20'&&!simplified(run)&&!/^(?:[ABCDFGJKLMN]|Final|Availability|Brief|Direction)$/.test(run)||!namesFor(run).includes(name)&&!(run==='D'&&name==='C01-repeat'))throw Error('Unknown case')
 const dir=path.join(base,run,name)
 const prompt=fs.readFileSync(path.join(dir,'prompt.txt'),'utf8')
 JSON.parse(prompt.split('## TEXT LABELS\n').at(-1))
 const label=run+'/'+name
 const id=crypto.createHash('sha256').update('quality-v1/'+label+JSON.stringify(config)+prompt).digest('hex')
 const file=path.join(dir,'receipt.json')
 const existing=fs.existsSync(file)
 let record=existing?JSON.parse(fs.readFileSync(file)):{id,...config}
 if(record.id!==id)throw Error('Frozen prompt changed')
 if(record.done)return
 if(existing&&!record.job)throw Error('Unknown POST outcome. Reconcile first.')
 const save=()=>fs.writeFileSync(file,JSON.stringify(record,null,2))
 let job
 if(!existing){
 const tokens=preflight(await request('/pricing'),prompt)
 console.log(label,tokens,'tokens',price,'VND')
 if(!live)return
 // Exclusive intent precedes the network request. No retries on ambiguous submission.
 fs.writeFileSync(file,JSON.stringify(record),{flag:'wx'})
 record.slot=reserve(base,label,id)
 record.tokens=tokens
 save()
 job=await request('/images/jobs',{id,body:{...config,prompt}})
 if(!/^[a-zA-Z0-9_-]+$/.test(job.id||''))throw Error('Missing job')
 record.job=job.id;save()
 }
 if(!live)return
 for(let n=0;n<220;n++){
 if(!job){try{job=await request('/images/jobs/'+record.job)}catch{await wait(3000);continue}}
 record.status=job.status
 if(job.price_vnd!=null)record.price=job.price_vnd
 save()
 if(record.price!=null&&record.price!==price)throw Error('Unexpected charge')
 if(job.status==='failed'){
 record.noChargeConfirmed=!!job.error?.message?.includes('KHÔNG bị trừ tiền');save()
 throw Error('Job failed, inspect receipt')
 }
 if(job.status==='succeeded'){
 if(record.price!==price)throw Error('No exact receipt')
 const img=job.data[0]
 let bytes
 if(img.b64_json)bytes=Buffer.from(img.b64_json,'base64')
 else{
 const u=new URL(img.url)
 if(u.protocol!=='https:')throw Error('Unexpected URL')
 const res=await fetch(u,{signal:AbortSignal.timeout(60000)})
 if(!res.ok)throw Error('Image unavailable')
 bytes=Buffer.from(await res.arrayBuffer())
 }
 const sharp=require('../../frontend/node_modules/sharp')
 const m=await sharp(bytes).metadata()
 if(m.width!==2560||m.height!==1440)throw Error('Resolution mismatch')
 fs.writeFileSync(path.join(dir,'original.'+m.format),bytes)
 await sharp(bytes).resize(960).jpeg({quality:94}).toFile(path.join(dir,'preview.jpg'))
 record.actual=[m.width,m.height];record.format=m.format;record.done=true;save()
 console.log('done',label,record.price);return
 }
 job=null;await wait(3000)
 }
 throw Error('Polling timeout, resume with the same command')
}
async function main(){
 const [run,selected,flag]=process.argv.slice(2)
 const live=flag==='--send'
 if(live&&!process.env.GPTI2_API_KEY)process.loadEnvFile('backend/.env')
 const names=selected?.split(',')||namesFor(run)
 if(!names.every(n=>namesFor(run).includes(n)||(run==='D'&&n==='C01-repeat')))throw Error('Invalid selection')
 if(run==='D'&&names.includes('C01-repeat')){
 const repeated=path.join(root,'D','C01-repeat')
 fs.mkdirSync(repeated,{recursive:true})
 for(const file of ['prompt.txt','selection.json','plan.json']){
 const to=path.join(repeated,file)
 if(!fs.existsSync(to))fs.copyFileSync(path.join(root,'D','C01',file),to,fs.constants.COPYFILE_EXCL)
 }
 }
 // At most two in flight. Do not start new jobs once an error occurs.
 let stop=false
 async function worker(){
 while(names.length&&!stop){
 const name=names.shift()
 try{await render(run,name,live)}catch(e){stop=true;console.error(run,name,e.message);process.exitCode=1}
 }
 }
 await Promise.all([worker(),worker()])
}
if(require.main===module)main().catch(e=>{console.error(e.message);process.exitCode=1})
module.exports={preflight,reserve,render}
