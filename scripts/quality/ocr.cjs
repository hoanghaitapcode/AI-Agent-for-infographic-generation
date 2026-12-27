const fs=require('node:fs')
const path=require('node:path')
const base=path.resolve(__dirname,'../../output/quality')
const deps=path.resolve(__dirname,'../../.tmp/quality-ocr/node_modules')
const {createWorker,PSM}=require(path.join(deps,'tesseract.js'))
const langs=path.join(deps,'../langs')
fs.mkdirSync(langs,{recursive:true})
for(const id of ['vie','eng']){
 const filename=id+'.traineddata.gz'
 fs.copyFileSync(path.join(deps,'@tesseract.js-data',id,'4.0.0_best_int',filename),path.join(langs,filename))
}
async function run(){
 const worker=await createWorker(['vie','eng'],1,{langPath:langs,cacheMethod:'none'})
 try{
 await worker.setParameters({tessedit_pageseg_mode:PSM.SPARSE_TEXT})
 for(const run of process.argv.slice(2)){
 const calibration=run==='sc08'
 const folder=path.join(base,run)
 for(const id of calibration?['before4','after4','after6']:fs.readdirSync(folder)){
 const dir=path.join(folder,id)
 if(calibration)fs.mkdirSync(dir,{recursive:true})
 const image=calibration?path.join(base,'../sc08',id.slice(0,-1),'r'+id.at(-1)+'.png'):path.join(dir,'original.png')
 const target=path.join(dir,'ocr.json')
 if(!fs.existsSync(image)||fs.existsSync(target))continue
 const start=Date.now()
 const {data}=await worker.recognize(image,{}, {blocks:true,text:true})
 const lines=(data.blocks||[]).flatMap(b=>b.paragraphs.flatMap(p=>p.lines.map(l=>({text:l.text.trim(),confidence:Math.round(l.confidence),box:l.bbox,words:l.words.map(w=>({text:w.text,box:w.bbox,confidence:w.confidence}))}))))
 fs.writeFileSync(target,JSON.stringify({lines,ms:Date.now()-start,engine:'Tesseract 6 vie+eng'}))
 console.log(run,id,lines.length,Date.now()-start)
 }
 }
 }finally{await worker.terminate()}
}
run().catch(e=>{console.error(e.message);process.exitCode=1})
