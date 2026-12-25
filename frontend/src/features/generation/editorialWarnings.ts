import type {Group} from "./useContentReview";

function normalize(value:string) {
  return value.normalize("NFC").toLowerCase().replace(/[.,!?;:]+$/gu,"").trim().replace(/\s+/gu," ");
}

export function editorialWarnings(g:Group, vi:boolean) {
  if (g.excluded) return [];
  const seen=new Set<string>();
  const warnings:string[]=[];
  const message=(item:number,note:string)=>warnings.push((vi?"Ý ":"Item ")+(item+1)+" · "+note);
  g.items.forEach((item,i)=>{
    if(item.excluded) return;
    const label=normalize(item.label);
    const desc=normalize(item.description);
    if(!label) message(i,vi?"Thiếu nhãn":"Missing label");
    else if(seen.has(label)) message(i,vi?"Trùng nhãn trong nhóm":"Repeated label in this group");
    else if(desc && (desc===label || (label.length>9 && desc.startsWith(label+" "))))
      message(i,vi?"Mô tả lặp lại nhãn":"Description repeats the label");
    seen.add(label);
    const visible=item.label+" "+item.description;
    if(item.origin==="source" && [...item.quote.matchAll(/(\d+(?:[.,]\d+)?)\s*(%|kg|km|USD|VND|₫)/gi)].some(([,n,u])=>
      visible.split(/[^0-9.,]+/).includes(n) && !visible.toLowerCase().includes(u.toLowerCase())))
      message(i,vi?"Kiểm tra đơn vị theo nguồn":"Check units against the source");
  });
  if(!seen.size && !g.heading.trim()) warnings.push(vi?"Nhóm chưa có nội dung":"Empty group");
  return warnings;
}
