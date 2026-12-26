const test=require('node:test'),assert=require('node:assert/strict')
const fs=require('node:fs'),path=require('node:path'),os=require('node:os')
const {preflight,reserve,render}=require('./bench.cjs')
const rate=price_vnd=>({currency:'VND',tiers:[{size:'2560x1440',quality:'low',price_vnd}],model_pricing:{},prompt_tokens_per_char:{ascii:0.2,other:1},prompt_free_tokens:100})
test('Brief20 permits only 20 reservations including unresolved requests',t=>{
 const root=fs.mkdtempSync(path.join(os.tmpdir(),'brief20-'))
 t.after(()=>fs.rmSync(root,{recursive:true,force:true}))
 for(let i=1;i<=20;i++)assert.equal(reserve(root,'Brief20/test',i),i)
 assert.throws(()=>reserve(root,'Brief20/test',21),/Budget exhausted/)
})
test('charge and surcharge guards',()=>{
 for(const price of [49,51,null])assert.throws(()=>preflight(rate(price),'hello'))
 assert.throws(()=>preflight({},'hello'))
 assert.throws(()=>preflight(rate(50),'ế'.repeat(101)))
 assert.equal(preflight(rate(50),'abc'),1)
})
test('stop on ambiguous POST and reserve at most 4000 VND',async t=>{
 const root=fs.mkdtempSync(path.join(os.tmpdir(),'quality-'))
 t.after(()=>fs.rmSync(root,{recursive:true,force:true}))
 const dir=path.join(root,'A','C01')
 fs.mkdirSync(dir,{recursive:true})
 fs.writeFileSync(path.join(dir,'prompt.txt'),'## TEXT LABELS\n{}')
 let count=0
 const api=async path=>{if(path==='/pricing')return rate(50);count++;throw Error('timeout')}
 await assert.rejects(render('A','C01',true,api,root),/timeout/)
 await assert.rejects(render('A','C01',true,api,root),/Reconcile/)
 assert.equal(count,1)
 for(let i=2;i<=80;i++)assert.equal(reserve(root,'case',i),i)
 assert.throws(()=>reserve(root,'case',81))
})

test('one shared 3000 VND ceiling for the P4 campaign',t=>{
 const root=fs.mkdtempSync(path.join(os.tmpdir(),'quality-p4-'))
 t.after(()=>fs.rmSync(root,{recursive:true,force:true}))
 for(let i=1;i<=60;i++)assert.equal(reserve(root,'FGJKLMN'[i%7]+'/test',i),i)
 for(const run of 'FGJKLMN')assert.throws(()=>reserve(root,run+'/test',61),/Budget exhausted/)
})

test('P5 caps unresolved and paid requests together at 33 images',t=>{
 const root=fs.mkdtempSync(path.join(os.tmpdir(),'quality-p5-'))
 t.after(()=>fs.rmSync(root,{recursive:true,force:true}))
 for(let i=1;i<=33;i++)assert.equal(reserve(root,'P5/test',i),i)
 for(const run of ['Release','Final','Availability','Brief','Direction'])assert.throws(()=>reserve(root,run+'/extra',34),/Budget exhausted/)
})

test('one shared 1200 VND ceiling for all simplified comparisons including pending charges',t=>{
 const root=fs.mkdtempSync(path.join(os.tmpdir(),'quality-s-'))
 t.after(()=>fs.rmSync(root,{recursive:true,force:true}))
 const runs=['SLocked','SBase','SNew','SHold','SExtra','SRecover','SBaseRecover','SFinal','SFinalH','SAgain','SAgainH','SContext']
 for(let i=1;i<=24;i++)assert.equal(reserve(root,runs[i%runs.length]+'/test',i),i)
 for(const run of runs)assert.throws(()=>reserve(root,run+'/test',25),/Budget exhausted/)
})
