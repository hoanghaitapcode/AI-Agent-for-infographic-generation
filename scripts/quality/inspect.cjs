const fs=require('node:fs')
const path=require('node:path')
const sharp=require('../../frontend/node_modules/sharp')
const root=path.resolve(__dirname,'../../output/quality')
function clean(s){return s.normalize('NFC').toLowerCase().replace(/[^\p{L}\p{M}\p{N}%₫$.,]+/gu,' ').replace(/[.,](?=\s|$)/g,'').trim().replace(/\s+/g,' ')}
function measures(s){return clean(s).match(/\d+(?:[.,]\d+)*(?:\s*(?:%|kg|km|usd|vnd|₫|triệu|tỷ))?/gu)||[]}

// Never treat approximate OCR as proof. Match each field separately so that
// changing column order does not by itself cause a failure.
function compare(labels,lines){
 const observed=' '+clean(lines.map(l=>l.text).join(' '))+' '
 const fields=[{group:'title',text:labels.title}]
 for(const group of labels.sections){
 for(const text of [group.heading,...(group.textLabels||[])].filter(Boolean))fields.push({group:group.id,text})
 }
 const frequencies=new Map()
 for(const field of fields){
 const text=clean(field.text)
 frequencies.set(text,(frequencies.get(text)||0)+1)
 }
 const warnings=[]
 for(const f of fields){
 const text=clean(f.text)
 const occurrences=observed.split(' '+text+' ').length-1
 const numbers=measures(f.text)
 const actual=new Set(measures(observed))
 if(numbers.some(n=>!actual.has(n)))warnings.push({...f,reason:'number/unit'})
 else if(!text||occurrences<frequencies.get(text))warnings.push({...f,reason:'verify lettering'})
 else if(text.length>=8&&occurrences>frequencies.get(text))warnings.push({...f,reason:'possible duplicate'})
 }
 return {status:lines.length?'manual review':'unavailable',fields:fields.length,warnings}
}

const quantile=(values,fraction)=>values.sort((a,b)=>a-b)[Math.floor((values.length-1)*fraction)]
const srgb=Array.from({length:256},(_,i)=>i<=10?i/3294.6:((i/255+.055)/1.055)**2.4)
async function readability(image,lines){
 const {data,info}=await sharp(image).removeAlpha().toColourspace('srgb').raw().toBuffer({resolveWithObject:true})
 const words=lines.flatMap(l=>l.words).filter(w=>w.confidence>=75&&clean(w.text).length>=3)
 const heights=[],contrasts=[]
 for(const {box:{x0,x1,y0,y1}} of words){
 const h=y1-y0
 if(h<5||h>info.height*.13)continue
 heights.push(h)
 const values=[]
 for(let y=y0;y<y1;y+=2)for(let x=x0;x<x1;x+=2){
 const i=(y*info.width+x)*3
 values.push(.2126*srgb[data[i]]+.7152*srgb[data[i+1]]+.0722*srgb[data[i+2]])
 }
 if(values.length>10)contrasts.push((quantile(values,.95)+.05)/(quantile(values,.05)+.05))
 }
 if(!heights.length||!contrasts.length)return null
 return {words:heights.length,medianGlyphHeight:Object.fromEntries([2560,1280,390].map(width=>[width,+(quantile(heights,.5)*width/info.width).toFixed(1)])),medianLocalContrast:+quantile(contrasts,.5).toFixed(1),below4_5:contrasts.filter(c=>c<4.5).length}
}
async function audit(){
 for(const run of process.argv.length>2?process.argv.slice(2):['A','B','C','D']){
 const folder=path.join(root,run)
 if(!fs.existsSync(folder))continue
 for(const id of fs.readdirSync(folder)){
 const dir=path.join(folder,id),file=path.join(dir,'receipt.json')
 if(!fs.existsSync(file))continue
 const receipt=JSON.parse(fs.readFileSync(file))
 if(!receipt.done)continue
 const labels=JSON.parse(fs.readFileSync(path.join(dir,'prompt.txt'),'utf8').split('## TEXT LABELS\n').at(-1))
 const ocr=path.join(dir,'ocr.json')
 const lines=fs.existsSync(ocr)?JSON.parse(fs.readFileSync(ocr)).lines:[]
 const result=compare(labels,lines)
 result.reading=await readability(path.join(dir,'original.'+receipt.format),lines)
 fs.writeFileSync(path.join(dir,'audit.json'),JSON.stringify(result,null,2))
 console.log(run,id,result.warnings.length+'/'+result.fields,result.reading?.medianGlyphHeight[390],result.reading?.medianLocalContrast)
 }
 }
}
if(require.main===module)audit().catch(e=>{console.error(e);process.exitCode=1})
module.exports={compare,clean}
