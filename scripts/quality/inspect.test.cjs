const {test}=require('node:test')
const assert=require('node:assert/strict')
const {compare}=require('./inspect.cjs')
const labels={title:"Báo cáo",sections:[{id:"g1",textLabels:["Tăng 15%","Doanh thu","Lợi nhuận"]}]}
const check=text=>compare(labels,[{text}]).warnings
test("compare fields independently with Vietnamese normalization",()=>{
 assert.equal(check("Doanh thu Báo cáo Lợi nhuận Tăng 15%".normalize("NFD")).length,0)
 assert.equal(check("Báo cáo Doanh thu Lợi nhuận Tăng 51%")[0].reason,"number/unit")
 assert.equal(check("Báo cáo Doanh thu Lợi nhuận Tăng 15")[0].reason,"number/unit")
 assert.equal(check("Bao cao Doanh thu Lợi nhuận Tăng 15%")[0].group,"title")
 assert.equal(check("Báo cáo Doanh thu Tăng 15%")[0].group,"g1")
 assert.equal(check("Báo cáo Doanh thu Lợi nhuận Tăng 15% Doanh thu")[0].reason,"possible duplicate")
 assert.equal(compare(labels,[]).status,"unavailable")
})
