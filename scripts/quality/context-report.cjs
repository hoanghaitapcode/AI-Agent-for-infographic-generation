// Offline report for the frozen SContext and SProbe campaigns.
const fs = require('node:fs')
const path = require('node:path')
const assert = require('node:assert/strict')
const root = path.resolve(__dirname,'../../output/quality/simplified')
const out = path.join(root,'SContext')
const briefs = require('./brief40.json')
const cases = require('./context.json')
const checks = require('./context-review.json')
const probe = require('./context-probe.json')
const read = file => JSON.parse(fs.readFileSync(file,'utf8'))
const modes = {B:'Đề ngắn', I:'Dữ kiện trong prompt', R:'Văn bản nguồn'}
const esc = v=>String(v).replaceAll('&','&amp;').replaceAll('<','&lt;').replaceAll('>','&gt;')
const pct = v => (100*v).toFixed(1).replace('.',',')+'%'
function load(id){
 const dir=path.join(root, id.startsWith('P') || id.endsWith('-I') ? 'SProbe':'SContext',id)
 const a=read(path.join(dir,'analysis.json'))
 assert.equal(a.calls,1)
 const {input,draft:d}=a
 const key=id.slice(0,3)
 const spec=[...cases,...probe].find(c=>c.id===key)
 const base=briefs.find(b=>b.id===key)
 const mode=id.split('-')[1]||key[0]
 assert.equal(input.audience,(base||spec).audience)
 assert.equal(input.goal,(base||spec).goal)
 assert.equal(input.prompt,mode==='B'?base.prompt:mode==='I'?spec.prompt+'\n\nDữ kiện tình huống:\n'+spec.source:spec.prompt)
 assert.equal(input.source,['B','I'].includes(mode)?'':spec.source)
 const row={id,mode,ms:a.ms,model:a.model,ok:a.success,input}
 if(!a.success){
  row.reason=checks.errors[id]
  assert(row.reason)
  return row
 }
 const p=fs.readFileSync(path.join(dir,'prompt.txt'),'utf8')
 const labels=JSON.parse(p.split('## TEXT LABELS\n').at(-1))
 assert.equal(labels.title,d.title)
 assert.equal(labels.sections.length,d.sections.length+1)
 assert.deepEqual(labels.sections[0].textLabels||[],d.subtitle?[d.subtitle]:[])
 for(const [i,g] of d.sections.entries()){
  const group=labels.sections[i+1]
  assert.equal(group.heading||'',g.heading)
  assert.deepEqual(group.textLabels||[],g.items.flatMap(x=>[x.label,x.description].filter(Boolean)))
 }
 const plan=read(path.join(dir,'plan.json'))
 const sel=read(path.join(dir,'selection.json'))
 const warnings=read(path.join(dir,'warnings.json'))||[]
 const chars=[d.title,d.subtitle,...d.sections.flatMap(g=>[g.heading,...g.items.flatMap(x=>[x.label,x.description])])].join('').length
 const items=d.sections.flatMap(g=>g.items)
 const quotes=items.filter(x=>x.quote).length
 Object.assign(row,{chars,quotes,count:items.length,sel,dense:plan.selected.dense,warnings,copy:d,prompt:p})
 if(['B','I','R'].includes(mode)){
  const mark=checks.scores[key][mode]
  assert.match(mark,/^[012]{4}$/)
  row.score=[...mark].reduce((v,m)=>v+Number(m),0)
  row.mark=mark
 }
 if(fs.existsSync(path.join(dir,'receipt.json'))){
  const rc=read(path.join(dir,'receipt.json'))
  assert(rc.done && rc.price===50 && rc.status==='succeeded')
  assert.deepEqual(rc.actual,[2560,1440])
  assert(fs.existsSync(path.join(dir,'original.png')))
  row.paid=rc.price
 }
 return row
}
const rows=[...briefs.flatMap(b=>Object.keys(modes).map(m=>load(b.id+'-'+m))),...[...cases.filter(c=>c.id.startsWith('X')),...probe].map(c=>load(c.id))]
const images=rows.filter(r=>r.paid)
assert.equal(images.length,4)
assert.equal(new Set(rows.map(r=>r.model)).size,1)
const ok=rows.filter(r=>r.ok)
const summary=[]
for(const m of ['B','I','R','X','P']){
 const all=rows.filter(r=>r.mode===m),good=all.filter(r=>r.ok)
 const sum=k=>good.reduce((s,r)=>s+r[k],0)
 summary.push({m,success:good.length,total:all.length,validChars:Math.round(sum('chars')/good.length),quotes:sum('quotes'),items:sum('count'),warnings:good.flatMap(r=>r.warnings).length})
}
const pairs=[]
for(const [x,y] of [['B','I'],['B','R'],['I','R']]){
 const matched=briefs.map(b=>[x,y].map(m=>ok.find(r=>r.id===b.id+'-'+m))).filter(p=>p.every(Boolean))
 const sums=[0,1].map(i=>matched.reduce((a,p)=>a+p[i].score,0))
 pairs.push({x,y,n:matched.length,ids:matched.map(p=>p[0].id.slice(0,3)),sums,better:matched.filter(([a,b])=>b.score>a.score).length,same:matched.filter(([a,b])=>b.score===a.score).length})
}
const metrics={model:rows[0].model,attempts:rows.length,compiled:ok.length,spend:images.reduce((a,i)=>a+i.paid,0),summary,pairs}
console.log(metrics)
fs.writeFileSync(path.join(out,'metrics.json'),JSON.stringify(metrics,null,2))
function card(r){
 const head='<article><small>'+esc(r.id)+' · '+(modes[r.mode]||'Có nguồn')+' · '+(r.ms/1000).toFixed(1)+' giây</small>'
 if(!r.ok)return head+'<p class="warning">'+esc(r.reason)+'</p><p>Không có bản nháp để duyệt. Không chấm điểm nội dung.</p></article>'
 const d=r.copy
 return head+'<h3>'+esc(d.title)+'</h3>'+esc(d.subtitle)+'<p class="note">'+r.chars+' ký tự · '+esc(r.sel.layoutId)+' / '+esc(r.sel.styleId)+(r.dense?' · Nhiều chữ':'')+'</p>'+
 (r.mark?'<b>'+r.score+'/8</b> · '+[...r.mark].join(' / '):'')+
 (r.warnings.length?'<p class="warning">Cần đối chiếu · '+esc(r.warnings.map(w=>w.value).join(' · '))+'</p>':'')+
 d.sections.map(g=>'<h4>'+esc(g.heading)+'</h4>'+g.items.map(i=>'<p><b>'+esc(i.label)+'</b> '+esc(i.description)+'</p>').join('')).join('')+
 '<details><summary>Trích dẫn và phần không in</summary>'+d.sections.flatMap(g=>g.items.map(i=>'<p>'+esc(i.label)+' · '+esc(i.origin)+' · '+esc(i.quote)+'</p>')).join('')+'<p>'+esc(d.missing.join(' · '))+'</p></details><details><summary>Prompt gửi đến worker</summary><pre>'+esc(r.prompt)+'</pre></details></article>'
}
function section(c){
 const group=rows.filter(r=>r.id.startsWith(c.id)),base=briefs.find(b=>b.id===c.id)||c
 return '<details class="case" id="'+c.id+'"><summary>'+c.id+' · '+esc(base===c?c.goal:base.prompt)+'</summary><p>'+esc(base.audience)+' · '+esc(base.goal)+'</p><p><b>Đề chi tiết</b> '+esc(c.prompt)+'</p><p><b>Dữ kiện</b> '+esc(c.source)+'</p>'+
 (c.checks?'<p><b>4 tiêu chí</b> '+esc(c.checks.join(' / '))+'</p>':'')+
 '<p class="finding">'+esc(checks.notes[c.id])+'</p><div class="grid">'+group.map(card).join('')+'</div></details>'
}
const html='<!doctype html><html lang="vi"><meta charset=utf-8><meta name=viewport content="width=device-width,initial-scale=1"><title>Guided · Kiểm toán theo ngữ cảnh</title><style>'+
 'body{font:16px/1.52 system-ui;color:#192e40;background:#f3f5f4;max-width:1400px;margin:auto;padding:2vw}small,h4,summary,a{color:#065c55}h1{font-size:clamp(28px,4vw,52px);line-height:1.12;margin:16px 0}h2{margin-top:38px}h3,h4,p{margin:10px 0}summary{cursor:pointer;font-weight:700;padding:6px 0}details.case,article,figure{padding:18px;background:white;border-radius:14px;margin:10px 0;min-width:0;overflow-wrap:anywhere}article{background:#f5f7f9}.grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,345px),1fr));gap:12px}.images{grid-template-columns:repeat(auto-fit,minmax(min(100%,530px),1fr))}img{width:100%;height:auto}pre{white-space:pre-wrap;overflow-wrap:anywhere;font-size:13px}.note,small{font-size:14px}.warning,.finding{background:#ffefcb;padding:10px;border-radius:6px}.finding{background:#dcf2ec}table{border-collapse:collapse;background:white;width:100%;text-align:left}td,th{padding:12px;border-bottom:1px solid #dfe8ed}.scroll{overflow:auto}</style>'+
 '<small>GUIDED / CONTENT FIRST · '+esc(metrics.model)+'</small><h1>Bối cảnh nào giúp người đọc hành động?</h1>'+
 '<p>'+rows.length+' lượt Gemini, một lần mỗi đầu vào · '+ok.length+' bản hợp lệ · 4 ảnh thật · '+metrics.spend+'đ tiền ảnh. Các tình huống và dữ kiện được dựng cho kiểm thử.</p>'+
 '<p class="finding">'+esc(checks.takeaway)+'</p><div class="scroll"><table><tr><th>Điều kiện</th><th>Có bản nháp</th><th>Ký tự TB</th><th>Ý có trích dẫn</th><th>Cảnh báo</th></tr>'+
 summary.map(s=>'<tr><td>'+({X:'4 bài kiểm tra riêng',P:'9 bài chẩn đoán'}[s.m]||modes[s.m])+'</td><td>'+s.success+'/'+s.total+'</td><td>'+s.validChars+'</td><td>'+s.quotes+'/'+s.items+'</td><td>'+s.warnings+'</td></tr>').join('')+
 '</table></div><p>Giữ cố định đối tượng, mục tiêu, tiếng Việt, mức chuẩn và khung 16:9. B là chủ đề ngắn có đối tượng và mục tiêu. I và R dùng cùng đề chi tiết và dữ kiện, đặt ở hai vị trí khác nhau. Mỗi cấu hình chạy một lần. Nhánh I được chạy sau. Kết quả có thể thay đổi giữa các lượt.</p>'+
 '<p>Hai đề I hết thời gian. R có 5 lỗi kiểm tra bản nháp và 1 lần hết thời gian. Chín bài chẩn đoán và bốn bài kiểm tra dùng nguồn riêng nằm ngoài 10 cặp chính. Các bài bổ sung này có 11/13 bản hợp lệ nên chưa thể kết luận việc dùng ô nguồn tự nó gây lỗi.</p><h2>Độ bao phủ mục tiêu chung</h2><p>Chấm thủ công 4 tiêu chí đặt trước cho từng đề, mỗi tiêu chí 0 nếu thiếu, 1 nếu đạt một phần và 2 nếu đủ. Chỉ xét chữ người đọc thấy, không chấm điểm tính đúng bằng thang này. Chỉ so sánh cặp cùng có kết quả.</p>'+
 pairs.map(p=>'<p><b>'+modes[p.x]+' → '+modes[p.y]+'</b> · '+p.n+' cặp · '+p.sums.map(s=>s+'/'+(p.n*8)+' ('+pct(s/(p.n*8))+')').join(' → ')+' · '+p.better+' tăng, '+p.same+' bằng, '+(p.n-p.better-p.same)+' giảm.</p>').join('')+
 '<p>Không thể tách ảnh hưởng của yêu cầu cụ thể hơn khỏi phần dữ liệu mới khi so B với I hoặc R. Giữa I và R, hệ thống cũng thay đổi schema trích dẫn và gợi ý độ dài. Thống kê ký tự chỉ tính phần chữ hiển thị trong các bản hợp lệ, bỏ khoảng cách giữa các trường.</p><h2>4 ảnh từ bản có nguồn riêng</h2><p>Chọn gợi ý đầu của Planner, không sửa chữ. Mở ảnh để xem bản gốc 2560 × 1440. Hai đề B02 và B10 bị từ chối, được thay bằng B04 và B05. Đây là kiểm tra ảnh đã tạo thành công, không phải so sánh ảnh trước và sau.</p><div class="grid images">'+images.map(r=>'<figure><a href="'+r.id+'/original.png"><img src="'+r.id+'/preview.jpg" alt="'+esc(r.copy.title)+'"></a><figcaption><b>'+r.id+' · '+r.sel.layoutId+' / '+r.sel.styleId+'</b><p>'+esc(checks.images[r.id])+'</p></figcaption></figure>').join('')+'</div>'+
 '<h2>Đối chiếu từng đầu vào</h2>'+briefs.map(b=>section(cases.find(c=>c.id===b.id))).join('')+
 '<h2>Ca kiểm tra dữ kiện và chẩn đoán</h2>'+[...cases.filter(c=>c.id.startsWith('X')),...probe].map(section).join('')+'<h2>Kết luận kiểm toán</h2><p>33/33 bản hợp lệ giữ đúng tiêu đề, tiêu đề phụ, nhóm, nhãn, mô tả và thứ tự đến TEXT LABELS. Worker giữ nguyên prompt. Kiểm tra này dừng ở dữ liệu gửi đi. Bốn ảnh được xem thủ công, chưa xác minh từng ký tự trên ảnh.</p><p>Thử cục bộ trên 52 ý ghi nguồn trong 15 bản nháp. Thêm ký tự ngoài trích dẫn làm cả 52 bản thử không qua kiểm tra. Thay riêng mô tả bằng một câu có số 98765% ngoài nguồn thì 52/52 vẫn hợp lệ và có cảnh báo. Đây là dữ liệu thử có chủ ý. Không gửi những thay đổi này đi tạo ảnh.</p>'+checks.audit.map(x=>'<p>'+esc(x)+'</p>').join('')+'</html>'
fs.writeFileSync(path.join(out,'index.html'),html)
