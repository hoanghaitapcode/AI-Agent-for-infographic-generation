// Offline only. Verify the complete measurement set before publishing a local comparison.
const fs = require('node:fs')
const path = require('node:path')
const assert = require('node:assert/strict')
const base = path.resolve(__dirname, '../../output/quality/p5')
const cases = require('./cases.json')
const weights = Object.entries(require('./rubric.json').criteria)
const prior = require('./p4-review.json')
const review = require('./p5-review.json')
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
for (const run of ['P5','Release','Final','Availability','Brief','Direction']) {
  for (const id of fs.readdirSync(path.join(base,run))) {
    const {success,ms,model,calls,revision} = json(run+'/'+id+'/analysis.json')
    assert.equal(calls,1)
    attempts.push({run,id,success,ms,model,calls,revision})
  }
}
function measure(c, run, rating) {
  const old = run.startsWith('../p4/')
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
  assert.equal(ratings.length,weights.length)
  return {url,input,ratings,note,score:score(ratings),height,groups:draft.sections.length,items:items.length,
    descriptions:items.filter(i=>i.description).length,chars:plan.profile.characters,labels:expected.length,
    level:plan.selected.reading.level,layout:plan.selected.layoutId,style:plan.selected.styleId}
}
const pairs = cases.map(c=>{
  const rows = matrix.filter(r=>r.Case===c.id)
  assert.deepEqual(rows.map(r=>r.Aspect).sort(),['16:9','1:1','9:16'])
  const run = rows[0].Run
  assert(rows.every(r=>r.Run===run))
  const a = measure(c,'../p4/'+(c.id==='C01'?'N':'L'),prior[c.id])
  const b = measure(c,run,review[c.id])
  assert.deepEqual(a.input,b.input)
  return {c,a,b}
})
const first = measure(cases.find(c=>c.id==='C04'),'Final',review.long)
const comparison = measure(cases.find(c=>c.id==='C03'),'Availability',review.ambiguous)
assert.equal(new Set(charges.map(x=>x.slot)).size,charges.length)
assert.equal(charges.length,fs.readdirSync(path.join(base,'reservations')).length)
const spent = charges.reduce((s,c)=>s+c.price,0)
assert(spent<=1650)
save('cost.json',{budget:1650,spent,remaining:1650-spent,charges,attempts})
const sum = (k,f)=>pairs.reduce((s,p)=>s+p[k][f],0)
const mean = (k,f)=>avg(pairs.map(p=>p[k][f]))
const stats = ['a','b'].map(k=>({score:mean(k,'score'),content:avg(pairs.map(p=>p[k].ratings[0])),
  chars:sum(k,'chars'),items:sum(k,'items'),descriptions:sum(k,'descriptions'),labels:sum(k,'labels'),
  meanHeight390:mean(k,'height')}))
console.table(stats)
console.table(pairs.map(({c,a,b})=>[c.id,a.score,b.score,a.chars,b.chars,a.height,b.height,b.level]))
save('results.json',{stats,weights,pairs,first,comparison})
const css = fs.readFileSync(path.join(__dirname,'p4-report.html'),'utf8').split('<style>')[1].split('</style>')[0]
const link = (href,label)=>'<a href="'+href+'">'+label+'</a>'
function figure(v,label) {
  const {url}=v
  return '<figure><figcaption>'+label+' · '+v.score+'/100 · '+v.chars+' ký tự</figcaption>'+
    link(url+'/original.png','<img alt="'+esc(label+' · '+v.input.prompt.slice(0,45))+'" src="'+url+'/preview.jpg">')+
    '<small>'+v.groups+' nhóm · '+v.items+' ý · '+v.descriptions+' diễn giải · '+v.height+' px ở 390 px<br>'+
    esc(v.layout+' / '+v.style+' · '+v.level)+'</small><div>'+
    [['original.png','Ảnh gốc'],['analysis.json','Gemini'],['plan.json','Planner'],['prompt.txt','Prompt ảnh'],['audit.json','OCR']]
      .map(([file,name])=>link(url+'/'+file,name)).join('')+'</div><p>'+esc(v.note)+'</p></figure>'
}
const names=['Software Engineer','Ngành Công nghệ thông tin','Frontend và Backend','Quy trình phần mềm','Vòng tuần hoàn nước','Hệ thống thương mại điện tử','Lộ trình học AI']
const th='<table><thead><tr><th>Tiêu chí</th><th>Trọng số</th><th>P4</th><th>P5</th></tr></thead><tbody>'
function table(get) {
  return th+weights.map(([w,n],i)=>'<tr><td>'+w+'</td><td>'+n+'%</td><td>'+get('a',i)+'</td><td>'+get('b',i)+'</td></tr>').join('')+'</tbody></table>'
}
const stat = (label,value)=>'<div><span>'+label+'</span><b>'+value+'</b></div>'
const count = matrix.reduce((n,r)=>n+Object.values(r.Levels).reduce((s,k)=>s+k,0),0)
const html = '<!doctype html><html lang="vi"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">'+
  '<title>7 đề infographic · P4 và P5</title><style>'+css+'nav a{background:white;border:1px solid #cadad5;text-decoration:none;padding:6px 12px;border-radius:18px}nav a:hover{background:#def1e7}figure{min-width:0}article{scroll-margin:12px}details figure{max-width:820px}aside{margin-top:14px}small{overflow-wrap:anywhere}</style>'+
  '<header><small>INFOGRAPHIC · P4 → P5</small><h1>Độ sâu nội dung qua 7 đề</h1><div class="stats">'+
  stat('Điểm ảnh trung bình',stats.map(v=>v.score).join(' → '))+
  stat('Số ý trên 7 đề',stats.map(v=>v.items).join(' → '))+
  stat('Ý có diễn giải',stats.map(v=>v.descriptions).join(' → '))+
  stat('Chi phí ảnh mới',spent+' / 1.650đ')+'</div></header><main><nav>'+
  pairs.map(({c},i)=>link('#'+c.id,c.id+' · '+names[i])).join('')+'</nav>'+
  '<p>Nhấn ảnh để xem bản gốc 2560 × 1440. Cùng đề, đầu ra tiếng Việt, mức standard, khung 16∶9, tự chọn bố cục và phong cách. GPT Image 2 · low · 50đ/ảnh.</p>'+
  '<p>Đọc ở kích thước nhỏ là điểm yếu của các đề nhiều chữ. Hãy xem cả phần giải thích lẫn độ dễ đọc khi so sánh.</p>'+
  '<p>Điểm nội dung trung bình '+stats.map(v=>v.content).join(' → ')+'/10. Chiều cao chữ ước tính ở màn hình rộng 390 px giảm từ '+stats[0].meanHeight390+' xuống '+stats[1].meanHeight390+' px.</p>'+
  '<details><summary>Điểm trung bình theo 9 tiêu chí và cách đo</summary>'+table((k,i)=>avg(pairs.map(p=>p[k].ratings[i])))+
  '<p>Chấm thủ công từng tiêu chí trên 10. Điểm tổng trên 100 theo trọng số P4. Mỗi đề có một ảnh chính mỗi phiên bản. Kết quả chịu ảnh hưởng của cả nội dung, lựa chọn thiết kế và biến thiên khi sinh ảnh.</p>'+
  '<p>Đếm ký tự của nội dung trong Planner. Các nhãn và diễn giải được kiểm tra nguyên văn tới prompt. Chiều cao chữ là trung vị khung từ do OCR nhận diện trên ảnh gốc, quy đổi về chiều rộng 390 px. Đây là ước lượng. Cảnh báo OCR cần đối chiếu bằng mắt.</p>'+
  '<p>Ba vòng phân tích trên 7 đề, hai lượt đo riêng khi dịch vụ lỗi và hai lượt kiểm tra bản sửa C03, C04. Tổng cộng '+attempts.length+' yêu cầu, '+attempts.filter(x=>!x.success).length+' lỗi. Mỗi lần phân tích gửi một yêu cầu Gemini. C02 và C03 dùng lần đo riêng sau HTTP 503 và timeout. Có thể mở ảnh đầu C03 và C04 trong từng mục bên dưới.</p>'+
  '<p>Đã kiểm tra '+count+' tổ hợp ngoại tuyến ở ba tỷ lệ. Không tính chi phí cho ảnh P4 lưu trước.</p></details><aside>'+
  link('cost.json','Chi phí và lịch sử gọi AI')+link('results.json','Số liệu')+link('matrix.json','Ma trận bố cục')+'</aside>'+
  pairs.map(({c,a,b},i)=>'<article id="'+c.id+'"><h2>'+c.id+' · '+names[i]+'</h2><p>'+esc(c.question)+'</p><div class="row">'+
    figure(a,'Trước · P4')+figure(b,'Sau · P5')+'</div><details><summary>Đề gốc và bảng điểm</summary><p>'+esc(c.prompt)+'</p>'+
    table((k,j)=>(k==='a'?a:b).ratings[j])+'</details>'+
    (c.id==='C03'?'<details><summary>Ảnh P5 đầu tiên trước khi chỉnh hướng truyền dữ liệu</summary>'+figure(comparison,'P5 · lượt đầu')+'</details>':'')+
    (c.id==='C04'?'<details><summary>Ảnh P5 đầu tiên trước khi sửa yêu cầu viết ngắn</summary>'+figure(first,'P5 · lượt đầu')+'</details>':'')+'</article>').join('')+'</main></html>'
fs.writeFileSync(path.join(base,'index.html'),html)
