// Offline only. Verify the complete measurement set before publishing a local comparison.
const fs = require('node:fs')
const path = require('node:path')
const assert = require('node:assert/strict')
const base = path.resolve(__dirname, '../../output/quality/simplified')
const cases = [...require('./cases.json'), ...require('./simplified.json')]
const frozen = require('./s-base.json').cases
const {createHash} = require('node:crypto')
const weights = Object.entries(require('./rubric.json').criteria)
const review = require('./s-review.json')
const prior = {...require('./p5-review.json'),...review.before}
const text = file => fs.readFileSync(path.join(base, file), 'utf8')
const json = file => JSON.parse(text(file))
const save = (file, data) => fs.writeFileSync(path.join(base, file), JSON.stringify(data, null, 2))
const esc = s => String(s).replaceAll('&','&amp;').replaceAll('<','&lt;').replaceAll('>','&gt;')
const round = n => +n.toFixed(1)
const avg = xs => round(xs.reduce((s,v)=>s+v,0)/xs.length)
const score = ratings => weights.reduce((s,[,w],i)=>s+w*ratings[i],0)/10
const artifacts = ['original.png','preview.jpg','prompt.txt','analysis.json','plan.json','audit.json']
const charges = [], attempts = []
const matrix = json('matrix.json')
assert.equal(matrix.length, cases.length*3)
for (const run of fs.readdirSync(base).filter(r=>r.startsWith('S') && r!=='SLocked')) {
  for (const id of fs.readdirSync(path.join(base,run))) {
    const {success,ms,model,calls,revision} = json(run+'/'+id+'/analysis.json')
    assert.equal(calls,1)
    attempts.push({run,id,success,ms,model,calls,revision})
  }
}
function measure(c, run, rating) {
  const old = run.startsWith('../p5/')
  const dir = run+'/'+c.id
  const url = old ? 'before/'+c.id : dir
  const receipt = json(dir+'/receipt.json')
  const {model,size,quality,slot,tokens,price} = receipt
  assert(receipt.done && price === 50 && receipt.n === 1 && size === '2560x1440' &&
    quality === 'low' && model === 'gpt-image-2' && receipt.background === 'opaque')
  if (!old) {
    assert.deepEqual(json('reservations/'+slot+'.json'),{name:dir,id:receipt.id,price})
    charges.push({dir,model,size,quality,slot,tokens,price})
  }
  if(old) for (const [name,hash] of Object.entries(frozen[c.id].hashes)) {
    assert.equal(createHash('sha256').update(fs.readFileSync(path.join(base,dir,name))).digest('hex'),hash)
  }
  if(run==='SLocked') {
    const source = matrix.find(r=>r.Case===c.id).Run+'/'+c.id
    fs.copyFileSync(path.join(base,source,'analysis.json'),path.join(base,dir,'analysis.json'))
  }
  const analysis = json(dir+'/analysis.json')
  const {draft,input} = analysis
  assert(analysis.success && analysis.calls===1 && input.prompt===c.prompt)
  const printed = JSON.parse(text(dir+'/prompt.txt').split('## TEXT LABELS\n').at(-1))
  const expected = [draft.title,draft.subtitle,...draft.sections.flatMap(s=>
    [s.heading,...s.items.flatMap(i=>[i.label,i.description])])].filter(Boolean)
  assert.deepEqual([printed.title,...printed.sections.flatMap(s=>[s.heading,...s.textLabels])].filter(Boolean),expected)
  const plan = json(dir+'/plan.json')
  const items = draft.sections.flatMap(s=>s.items)
  const height = json(dir+'/audit.json').reading.medianGlyphHeight[390]
  if(old) {
    fs.mkdirSync(path.join(base,url),{recursive:true})
    for (const file of artifacts) fs.copyFileSync(path.join(base,dir,file),path.join(base,url,file))
  }
  const [ratings, note] = rating
  if(ratings) assert.equal(ratings.length,weights.length)
  return {url,input,ratings,note,score:ratings?score(ratings):null,height,groups:draft.sections.length,items:items.length,
    descriptions:items.filter(i=>i.description).length,chars:plan.profile.characters,labels:expected.length,
    level:plan.selected.reading.level,layout:plan.selected.layoutId,style:plan.selected.styleId}
}
const pairs = cases.map(c=>{
  const rows = matrix.filter(r=>r.Case===c.id)
  assert.deepEqual(rows.map(r=>r.Aspect).sort(),['16:9','1:1','9:16'])
  const run = rows[0].Run
  assert(rows.every(r=>r.Run===run))
  const a = measure(c, frozen[c.id]?'../p5/'+path.dirname(frozen[c.id].path):'SBase',prior[c.id])
  const b = measure(c,run,review.after[c.id])
  assert.deepEqual(a.input,b.input)
  const changed = a.layout!==b.layout || a.style!==b.style
  assert.equal(changed,Boolean(review.locked[c.id]))
  const locked = changed ? measure(c,'SLocked',[null,review.locked[c.id]]) : null
  if(locked) {
    assert.equal(locked.layout,a.layout)
    assert.equal(locked.style,a.style)
    assert.equal(text(locked.url+'/prompt.txt').split('## TEXT LABELS\n').at(-1),text(b.url+'/prompt.txt').split('## TEXT LABELS\n').at(-1))
  }
  const extra = review.extra[c.id] ? measure(c,'SNew',[null,review.extra[c.id]]) : null
  return {c,a,b,extra,locked}
})
assert.equal(new Set(charges.map(x=>x.slot)).size,charges.length)
assert.equal(charges.length,fs.readdirSync(path.join(base,'reservations')).length)
const spent = charges.reduce((s,c)=>s+c.price,0)
assert(spent<=1200)
save('cost.json',{budget:1200,spent,remaining:1200-spent,charges,attempts})
function summary(pairs) {
const sum = (k,f)=>pairs.reduce((s,p)=>s+p[k][f],0)
const mean = (k,f)=>avg(pairs.map(p=>p[k][f]))
return ['a','b'].map(k=>({score:mean(k,'score'),content:avg(pairs.map(p=>p[k].ratings[0])),
  chars:sum(k,'chars'),items:sum(k,'items'),descriptions:sum(k,'descriptions'),labels:sum(k,'labels'),
  meanHeight390:mean(k,'height')}))
}
const stats = summary(pairs.slice(0,7))
const additional = summary(pairs.slice(7))
const all = summary(pairs)
console.log({stats,additional,all,spent,attempts:attempts.length})
console.table(pairs.map(({c,a,b})=>[c.id,a.score,b.score,a.chars,b.chars,a.height,b.height,b.level]))
save('results.json',{stats,additional,all,weights,pairs})
const css = fs.readFileSync(path.join(__dirname,'p4-report.html'),'utf8').split('<style>')[1].split('</style>')[0]
const link = (href,label)=>'<a href="'+href+'">'+label+'</a>'
function figure(v,label) {
  const {url}=v
  return '<figure><figcaption>'+label+' · '+(v.score?v.score+'/100 · ':'')+v.chars+' ký tự</figcaption>'+
    link(url+'/original.png','<img alt="'+esc(label+' · '+v.input.prompt.slice(0,45))+'" src="'+url+'/preview.jpg">')+
    '<small>'+v.groups+' nhóm · '+v.items+' ý · '+v.descriptions+' diễn giải · '+v.height+' px ở 390 px<br>'+
    esc(v.layout+' / '+v.style+' · '+v.level)+'</small><div>'+
    [['original.png','Ảnh gốc'],['analysis.json','Gemini'],['plan.json','Planner'],['prompt.txt','Prompt ảnh'],['audit.json','OCR']]
      .map(([file,name])=>link(url+'/'+file,name)).join('')+'</div><p>'+esc(v.note)+'</p></figure>'
}
const names=['Software Engineer','Ngành Công nghệ thông tin','Frontend và Backend','Quy trình phần mềm','Vòng tuần hoàn nước','Hệ thống thương mại điện tử','Lộ trình học AI','Thiết kế âm thanh','Tàu hỏa và máy bay','Tái chế lon nhôm']
const th='<table><thead><tr><th>Tiêu chí</th><th>Trọng số</th><th>Trước</th><th>Sau</th></tr></thead><tbody>'
function table(get) {
  return th+weights.map(([w,n],i)=>'<tr><td>'+w+'</td><td>'+n+'%</td><td>'+get('a',i)+'</td><td>'+get('b',i)+'</td></tr>').join('')+'</tbody></table>'
}
const stat = (label,value)=>'<div><span>'+label+'</span><b>'+value+'</b></div>'
const count = matrix.reduce((n,r)=>n+Object.values(r.Levels).reduce((s,k)=>s+k,0),0)
const line=(data,key)=>data.map(s=>s[key].toLocaleString('vi-VN')).join(' → ')
const gallery = pairs.map(({c,a,b,extra,locked},i)=>
  '<article id="'+c.id+'"><h2>'+c.id+' · '+names[i]+'</h2><p>'+esc(c.question||c.prompt)+'</p><div class="row">'+
    figure(a,'Trước · P5')+figure(b,'Sau · S07')+'</div><p><b>Yêu cầu đối chiếu</b> · '+esc(c.required)+'</p>'+
    '<details><summary>Đề gốc và bảng điểm</summary><p>'+esc(c.prompt)+'</p>'+table((k,j)=>(k==='a'?a:b).ratings[j])+'</details>'+
    (locked?'<details><summary>Giữ nguyên nội dung mới, dùng thiết kế cũ</summary>'+figure(locked,'Khóa thiết kế P5')+'</details>':'')+
    (extra?'<details><summary>Ảnh thử trước khi cho phép bỏ diễn giải</summary>'+figure(extra,'Lượt thử')+'</details>':'')+'</article>').join('')
const html = `<!doctype html><html lang="vi"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Content-first · P5 và S07</title><style>${css}
nav a{background:white;border:1px solid #cadad5;text-decoration:none;padding:6px 12px;border-radius:18px}
nav a:hover{background:#def1e7}figure{min-width:0}article{scroll-margin:12px}details figure{max-width:880px}aside{margin:14px 0}small{overflow-wrap:anywhere}
</style><header><small>CONTENT-FIRST · P5 → S07</small><h1>10 cặp infographic trước và sau khi đơn giản hóa</h1>
<div class="stats">${stat('Điểm trung bình 7 đề cũ',line(stats,'score'))}${stat('Điểm 3 đề bổ sung',line(additional,'score'))}${stat('Nội dung 10 đề trên 10',line(all,'content'))}${stat('Chi phí ảnh mới',spent.toLocaleString('vi-VN')+' / 1.200đ')}</div></header>
<main><nav>${pairs.map(({c},i)=>link('#'+c.id,c.id+' · '+names[i])).join('')}</nav>
<p><b>Điểm trung bình 10 đề đạt ${line(all,'score')}/100.</b> Bản mới thể hiện tốt hơn quy trình năm bước và luồng đặt hàng. Nghề nghiệp, ngành học và lộ trình AI thiếu chi tiết. Nên giữ bước duyệt trước khi sinh ảnh.</p>
<p>Nhấn ảnh để xem bản gốc. Cùng đề, tiếng Việt, mức standard, khung 16∶9, tự đề xuất thiết kế. GPT Image 2 · low · 2560 × 1440 · 50đ/ảnh.</p>
<details><summary>Độ bao phủ, điểm và cách đo</summary>
<p>Trên 7 đề gốc, số ý ${line(stats,'items')}, số ý có diễn giải ${line(stats,'descriptions')}, ký tự ${line(stats,'chars')}. Điểm nội dung ${line(stats,'content')}/10. Chiều cao chữ ước tính ở 390 px ${line(stats,'meanHeight390')} px.</p>
<p>Bảng dưới là điểm trung bình 10 đề. Chấm thủ công theo 9 tiêu chí, dùng lại điểm P5 đã lưu cho 7 đề gốc. Điểm cao vẫn cần kiểm tra ý bắt buộc và tính chính xác trước khi xuất bản.</p>
${table((k,i)=>avg(pairs.map(p=>p[k].ratings[i])))}
<p>Mỗi phiên bản có một ảnh chính mỗi đề. Ba đề bổ sung được chọn trước và đã xem ở lượt thử. Đây là phép đo thăm dò, chịu ảnh hưởng của cả Gemini, thiết kế và model ảnh. Các nhận xét về nội dung là đánh giá biên tập, chưa kiểm chứng nguồn bên ngoài.</p>
<p>Mọi nhãn và diễn giải khớp nguyên văn đến prompt. Đã kiểm tra ${count.toLocaleString('vi-VN')} tổ hợp ngoại tuyến ở ba tỷ lệ. Chiều cao chữ ước tính bằng trung vị chiều cao khung từ OCR, quy đổi về rộng 390 px. OCR có thể đọc sai dấu tiếng Việt.</p>
<p>${attempts.length} yêu cầu Gemini, mỗi lần phân tích gọi đúng một lần. Có ${attempts.filter(x=>!x.success).length} lượt lỗi dịch vụ được đo lại riêng. Không chọn lại khi đã có kết quả. Ba ảnh khóa thiết kế dùng lại nội dung mới. Bốn ảnh thử và ba ảnh khóa thiết kế chỉ dùng để đối chiếu.</p>
<p>Bảy ảnh P5 lưu sẵn được xác minh bằng SHA-256. Chi phí mới gồm 3 ảnh đối chứng, 10 ảnh cuối, 4 ảnh thử và 3 ảnh khóa thiết kế.</p></details>
<aside>${link('cost.json','Chi phí và lịch sử gọi AI')}${link('results.json','Số liệu')}${link('matrix.json','Ma trận bố cục')}</aside>
<details><summary>Kiểm thử Studio trên trình duyệt với nhà cung cấp AI giả lập</summary><aside>
${['01-brief','02-review','03-design','04-mobile','05-result'].map((v,i)=>link('ui/'+v+'.png',['Nhập đề','Duyệt nội dung','Chọn thiết kế','Di động','Kết quả'][i])).join('')}${link('ui/trace.json','Thứ tự yêu cầu')}</aside></details>
${gallery}</main></html>`
fs.writeFileSync(path.join(base,'index.html'),html)
