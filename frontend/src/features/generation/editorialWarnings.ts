import type {Draft, Group} from "./useContentReview";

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

// Ask a targeted review question, never infer a factual error or rewrite copy.
export function coverageHint(draft: Draft, vi: boolean) {
  const groups = draft.sections.filter(g => !g.excluded && g.items.some(i => !i.excluded && i.label.trim()));
  const intent = draft.designIntent;
  if (!groups.length || !intent) return "";
  switch (intent.structure) {
    case "overview":
      if (intent.purpose === "career_overview" && groups.length < 5)
        return vi ? "Kiểm tra nhiệm vụ, kỹ năng, công cụ, nơi làm việc và hướng phát triển. Bạn có thể gộp các ý liên quan."
          : "Check tasks, skills, tools, workplaces and possible progression. Related topics can share a group.";
      break;
    case "cycle":
      return vi ? "Bước cuối đưa chu trình về điểm bắt đầu như thế nào? Kiểm tra phần giải thích bên cạnh mũi tên."
        : "How does the last stage lead back to the first? Check the explanation alongside the arrow.";
    case "timeline":
      return vi ? "Kiểm tra kết quả ở từng mốc. Nếu đây là kế hoạch học, hãy phân biệt thời gian học với thời gian thực hiện một lần."
        : "Check each milestone’s outcome. For learning plans, distinguish the study period from the duration of a single task.";
    case "comparison": {
      const rows = groups.filter(g => g.relationship === "paired");
      if (rows.length < 2) break;
      const labels = rows.map(g => g.items.filter(i => !i.excluded).map(i => normalize(i.label)));
      if (labels.some(row => row.length !== labels[0].length || row.some((label, i) => label !== labels[0][i])))
        return vi ? "Kiểm tra xem các hàng có cùng đối tượng so sánh và cùng thứ tự cột hay chưa."
          : "Check that every row compares the same alternatives in the same column order.";
      break;
    }
  }
  return "";
}
