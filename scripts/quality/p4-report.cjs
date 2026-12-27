// Rebuild the local P4 report from frozen fixtures. No network or provider keys.
const fs = require('node:fs')
const path = require('node:path')
const assert = require('node:assert/strict')
const root = path.resolve(__dirname, '../../output/quality/p4')
const at = f => path.join(root,f)
const read = f => fs.readFileSync(at(f),'utf8')
const json = f => JSON.parse(read(f))
const exists = f => fs.existsSync(at(f))
const esc = s => s.replaceAll('&','&amp;').replaceAll('<','&lt;').replaceAll('>','&gt;')
const link = (f,label) => {
 assert(exists(f),f)
 return '<a href="'+f+'">'+label+'</a>'
}
const prior = require('./review.json')
const review = require('./p4-review.json')
const criteria = Object.entries(require('./rubric.json').criteria)
function score(a){
 assert.equal(a.length,criteria.length)
 return criteria.reduce((sum,[,weight],i)=>sum+weight*a[i],0)/100
}
const fmt = a => a.toLocaleString('vi-VN',{minimumFractionDigits:2,maximumFractionDigits:2})
const mean = (rows,k) => rows.reduce((sum,r)=>sum+r[k],0)/rows.length
const paired = Object.entries(review).map(([id,[scores]],i)=>({id,old:score(prior[i].B),now:score(scores),oldContent:prior[i].B[0],content:scores[0]}))
const main = paired.slice(1)
const calls=[],charges=[]
for(const run of ['E','H','I','J','K','L','F','M','N']){
 for(const id of fs.readdirSync(at(run))){
  const key=run+'/'+id
  if(exists(key+'/analysis.json')){
   const {model,calls:n,success,ms,revision}=json(key+'/analysis.json')
   assert.equal(n,1)
   calls.push({key,model,calls:n,success,ms,revision})
  }
  if(!exists(key+'/receipt.json'))continue
  const p=json(key+'/receipt.json')
  assert(p.done&&p.price===50&&p.quality==='low'&&p.model==='gpt-image-2')
  assert.deepEqual(p.actual,[2560,1440])
  assert.equal(json('reservations/'+p.slot+'.json').id,p.id)
  if(run==='K') {
   const labels=f=>read(f+'/prompt.txt').split('## TEXT LABELS\n')[1]
   assert.equal(labels(key),labels('../B/'+id))
   assert.deepEqual(json(key+'/selection.json'),require('./locked.json')[id])
  }
  charges.push({key,model:p.model,quality:p.quality,price:p.price,slot:p.slot,tokens:p.tokens,size:p.size})
 }
}
const spent=charges.reduce((sum,c)=>sum+c.price,0)
assert(spent<=3000)
assert.equal(charges.length,fs.readdirSync(at('reservations')).length)
assert.equal(new Set(charges.map(c=>c.slot)).size,charges.length)
const budget={limit:3000,spent,remaining:3000-spent,calls,charges,criteria,paired}
fs.writeFileSync(at('cost.json'),JSON.stringify(budget,null,2))
const seen = new Set()
function card(key,title,points){
 const before=key.startsWith('B/')
 if(before){
  fs.mkdirSync(at(key),{recursive:true})
  for(const f of ['preview.jpg','original.png','plan.json','prompt.txt','analysis.json','audit.json'])
    fs.copyFileSync(at('../'+key+'/'+f),at(key+'/'+f))
 }else seen.add(key)
 const {selected,profile}=json(key+'/plan.json')
 const audit=json(key+'/audit.json')
 const links=[['original.png','Ảnh gốc'],['prompt.txt','Prompt ảnh'],['plan.json','Planner'],['analysis.json','Gemini'],['audit.json','OCR']]
 const image=link(key+'/original.png','<img width="960" height="540" alt="'+esc(title+' '+key)+'" src="'+key+'/preview.jpg">')
 return '<figure><figcaption>'+esc(title)+(points?' · '+fmt(points)+'/10':'')+'</figcaption>'+image+
 '<small>'+selected.layoutId+' × '+selected.styleId+' · '+profile.characters+' ký tự · '+selected.reading.level+
 (selected.styleConflict?' · Cặp đã cảnh báo':'')+' · '+audit.reading.medianGlyphHeight[390]+'px</small><div>'+
 links.filter(([f])=>exists(key+'/'+f)).map(([f,name])=>link(key+'/'+f,name)).join(' ')+'</div></figure>'
}
const row=(a,b)=>'<div class="row">'+a+b+'</div>'
const article=(t,b)=>'<article><h2>'+esc(t)+'</h2>'+b+'</article>'
const text=t=>'<p>'+esc(t)+'</p>'
const pairHtml=paired.map(({id,old,now},i)=>{
 const [scores,note]=review[id]
 const k=(i?'L/':'N/')+id
 const table='<details><summary>Điểm theo tiêu chí</summary><table><tr><th>Tiêu chí</th><th>Tỷ trọng</th><th>P3</th><th>P4</th></tr>'+
 criteria.map(([name,w],j)=>'<tr><td>'+name+'</td><td>'+w+'%</td><td>'+prior[i].B[j]+'</td><td>'+scores[j]+'</td></tr>').join('')+'</table></details>'
 return article(id+' · '+prior[i].title,text(json(k+'/analysis.json').input.prompt)+row(card('B/'+id,'P3',old),card(k,i?'P4 · L':'P4 · N, đo riêng',now))+text(note)+table)
}).join('')
const controls=['Cùng bố cục, thay nhân vật bằng bộ vật dụng nhìn từ trên xuống. Công cụ xuất hiện trong tranh nhưng không có tên trong phần chữ cũ.','Tách bốn nhánh quanh tâm, chất liệu giấy giữ được phân cấp. Phần định nghĩa hơi nhỏ.','Người dùng khóa một cặp yếu. Các hàng vẫn đối chiếu đúng cột, model vẫn vẽ đường nối giữa hai bên.','Đúng đường đi 5 bước. Phong cảnh pixel cạnh tranh với chữ nhỏ.','Vòng giấy gấp thể hiện đường quay lại rõ ràng, phần chữ giữ cả cách dùng từ cũ.','Màu khối lắp ghép tách phần kho, máy chủ và thanh toán. Chữ mô tả nhỏ.','Tranh màu nước có điểm đầu và cờ đích. Mốc 1–2 và 3–4 vẫn gộp theo nội dung P3.']
const locked=paired.map(({id},i)=>article(id+' · '+prior[i].title,row(card('B/'+id,'P3'),card('K/'+id,'P4 · Khóa lựa chọn'))+text(controls[i]))).join('')
const notes={'F/T05':'Chỉ nêu đúng 3 thao tác Git. Pull còn được giải thích giản lược.','F/T06':'Đủ 4 khâu. Khâu chọn sách vẫn thiên về hành động, thiếu kết quả riêng.','N/T01':'Có công cụ thực tế. Khoảng cách giữa tập sự và giám đốc nghệ thuật quá lớn.','N/T02':'Có cùng tiêu chí, ví dụ và điều kiện. Khả năng phát điện phụ thuộc điều kiện thời tiết.','N/T04':'Giai đoạn cuối đã nhắc đến đẻ trứng.','J/C01':'Đủ góc nhìn, còn lặp nghĩa ở gỡ lỗi và tên cấp bậc.','J/C02':'Đủ nhóm, phụ đề dài.','J/C03':'Có cùng ví dụ đăng nhập. Biểu đồ tròn trang trí thiếu dữ liệu.','J/C07':'Có sản phẩm mỗi tháng nhưng tiêu đề hứa hẹn quá mức.'}
const cards=run=>'<div class="row">'+charges.filter(c=>c.key.startsWith(run+'/')&&c.key!=='N/C01').map(({key})=>'<section>'+card(key,key+' · '+json(key+'/analysis.json').input.prompt)+text(notes[key]||'')+'</section>').join('')+'</div>'
const extra=article('Bốn đề nghề nghiệp',cards('M'))+article('Chủ đề mở rộng',cards('N')+cards('F'))
const pilot=article('Bản thử trước vòng rút gọn',cards('J'))
assert.equal(seen.size,charges.length)
const trace=['E','H','I','J','L','F','M','N'].map(run=>{
 const part=calls.filter(c=>c.key[0]===run)
 return '<p><strong>'+run+' · '+part.filter(c=>c.success).length+'/'+part.length+'</strong> '+part.map(c=>link(c.key+'/analysis.json',c.key.slice(2)+(c.success?'':' ×'))).join(' ')+'</p>'
}).join('')
const sections=[pairHtml,locked,extra,pilot,trace]
const old=mean(main,'old'),now=mean(main,'now')
const info={old,now,oldContent:mean(main,'oldContent'),content:mean(main,'content'),spent,remaining:3000-spent,images:charges.length,analyses:calls.length,successful:calls.filter(c=>c.success).length}
const html=fs.readFileSync(path.join(__dirname,'p4-report.html'),'utf8').replace(/@@(\w+)@@/g,(_,name)=>{
 if(name==='panels')return sections.map((s,i)=>'<div class="panel"'+(i?' hidden':'')+'>'+s+'</div>').join('')
 assert(name in info,name)
 return ['old','now','oldContent','content'].includes(name)?fmt(info[name]):info[name].toLocaleString('vi-VN')
})
fs.writeFileSync(at('index.html'),html)
console.log(info,paired)
