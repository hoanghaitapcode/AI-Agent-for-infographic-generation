import { useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import { readJsonObject, requestJson } from "@/lib/api/client";
import type { ImageLayout, LayoutSelection, VisualStyle } from "@/features/images/api";
import type { Review } from "./useContentReview";
import css from "./DesignPlanner.module.css";

type Plan = LayoutSelection & {
  shape: string; hero: string; reason: string; dense: boolean; mismatch: boolean; styleConflict:boolean;
  reading?: { level:"comfortable"|"balanced"|"tight"|"overloaded"; pressure:string; group?:number };
  blocks: {id: string; presentation: string; emphasis: string}[];
};
type Response = {crowded?:boolean; plans:Plan[]; selected:Plan; profile:{structure:string; density:string}};
function decode(raw: unknown) {
  const data = readJsonObject(raw);
  if (!Array.isArray(data.plans) || !data.plans.every(p => p && Array.isArray(p.blocks)) || !data.selected) throw Error("Invalid plans");
  return data as Response;
}
function selection(p: LayoutSelection) {
  return { layoutId:p.layoutId || undefined, variantId:p.variantId || undefined, styleId:p.styleId || undefined };
}

function readingAdvice(p:Plan,vi:boolean) {
  const r=p.reading;
  const label=vi?"Nhóm "+r?.group:"Group "+r?.group;
  switch(r?.pressure){
    case "title": return vi?"Tiêu đề dài. Hãy chuyển ý phụ xuống phụ đề.":"Long title. Move supporting words to the subtitle.";
    case "item": return vi?label+" có một ý dài. Hãy rút gọn mô tả.":label+" has a long item. Shorten its description.";
    case "wrap": return vi?label+" có thể xuống dòng nhiều. Rút gọn diễn giải hoặc chọn bố cục rộng hơn.":label+" may wrap across too many lines. Shorten the text or choose a wider layout.";
    case "group":
    case "uneven": return vi?label+" nhiều chữ. Hãy tách nhóm hoặc rút gọn diễn giải.":label+" is crowded. Split the group or shorten descriptions.";
    case "groups": return vi?"Nhiều nhóm cho bố cục này. Hãy thử bố cục lưới.":"Too many groups for this layout. Try a grid.";
    case "items": return vi?"Nhiều ý trên một ảnh. Hãy gộp các ý trùng nhau.":"Many items on one page. Merge repeated ideas.";
    default: return vi?"Nhiều chữ cho bố cục này. Có thể rút gọn diễn giải để dễ đọc hơn.":"This design is text-heavy. Consider shorter descriptions.";
  }
}

type Props = {
  project:string; artifact:string; review:Review; locked:boolean; size?:string;
  draft:LayoutSelection; layouts?:ImageLayout[]; styles?:VisualStyle[]; choose:(v:LayoutSelection)=>void;
};

export function DesignPlanner({project,artifact,review:r,locked,size,draft,layouts,styles,choose}:Props) {
  const [result,setResult] = useState<{key:string; version:number; data?:Response}>();
  const version = r.dirty ? undefined : r.saved?.version;
  const key = JSON.stringify({version,options:{...selection(draft),size}});
  const path = "/api/v1/projects/"+project+"/artifacts/"+artifact+"/content/plans";
  useEffect(()=>{
    if (!version) return;
    const controller = new AbortController();
    const timer = setTimeout(() => {
      requestJson(path,{method:"POST",body:JSON.parse(key),signal:controller.signal,timeoutMs:8000},decode)
        .then(data=>{if (!controller.signal.aborted) setResult({key,version,data});})
        .catch(()=>{if (!controller.signal.aborted) setResult({key,version});});
    },120);
    return ()=>{clearTimeout(timer); controller.abort();};
  },[key,path,version]);
  const {vi}=r;
  const lang=vi?"vi":"en";
  const data=result && result.version===version && result.key===key ? result.data : undefined;
  const groups=r.draft?.sections.filter(g=>!g.excluded && (g.items.length?g.items.some(i=>!i.excluded):g.heading)) ?? [];
  const picked=data?.selected;
  const complete=!!draft.layoutId && (!!draft.styleId || !styles?.length);
  return <div className={css.panel}>
    <div className={css.bar}><strong>{complete ? (vi?"Thiết kế đã chọn":"Selected design") : (vi?"Thiết kế gợi ý":"Suggested designs")}</strong>
      {r.step==="result" && <Button type="button" variant="outline" size="sm" disabled={locked} onClick={()=>r.setStep("review")}>{vi?"Sửa nội dung":"Edit content"}</Button>}
    </div>
    {!data && <p role="status">{result?.key===key ? (vi?"Chưa có gợi ý. Bạn có thể tự chọn bên dưới.":"Suggestions unavailable. Choose manually below.") : (vi?"Đang ghép bố cục và phong cách…":"Matching designs…")}</p>}
    {data?.crowded && !complete && <p className={css.warning} data-testid="no-room" role="status">
      {vi?"Các phương án phù hợp đều chật. Bạn có thể rút gọn diễn giải, đổi khổ ảnh hoặc giữ nguyên.":"All matching options are crowded. Shorten optional details, change the canvas or keep the copy."}
    </p>}
    {data?.plans.length===0 && groups.length===0 && <p>{vi?"Chỉ có tiêu đề. Bạn có thể chọn phong cách bên dưới.":"Title only. Select a style below."}</p>}
    {data?.plans.length===0 && groups.length>0 && <p>{vi?"Chưa có phương án phù hợp. Bạn có thể chỉnh lựa chọn bên dưới.":"No matching plan. Adjust your choices below."}</p>}
    {data && !picked?.dense && !data.crowded && groups.length>0 &&
      <small role="status">{vi?"Mật độ chữ trong ngưỡng gợi ý":"Copy fits the estimated space"}</small>}
    {(draft.styleId || draft.layoutId) && <Button type="button" variant="ghost" size="sm" disabled={locked}
      onClick={()=>choose({})}>{vi?"Bỏ lựa chọn và xem lại gợi ý":"Clear choices and view suggestions"}</Button>}
    {!!data?.plans.length && <>
      <p>{complete ? (vi?"Đổi bố cục hoặc phong cách bên dưới.":"Change layout or style below.") :
        draft.styleId ? (vi?"Các bố cục giữ phong cách bạn chọn.":"Layouts keep your selected style.") :
        draft.layoutId ? (vi?"Các phong cách giữ bố cục bạn chọn.":"Styles keep your selected layout.") :
        (vi?"Đang để Tự do. Chọn thẻ để áp dụng cả bố cục và phong cách.":"Freeform is active. Select a card to apply its layout and style.")}</p>
      <div className={css.cards}>
        {data.plans.map((p,index)=>{
          const layout=layouts?.find(l=>l.id===p.layoutId);
          const style=styles?.find(s=>s.id===p.styleId);
          const active=JSON.stringify(selection(p))===JSON.stringify(selection(draft));
          const why=p.reason==="cycle" ? (vi?"Nối các bước thành vòng khép kín":"Show how the cycle repeats") :
            p.reason==="timeline" ? (vi?"Sắp xếp theo mốc thời gian":"Follow the timeline") :
            p.reason==="comparison" ? (vi?"Đối chiếu cùng tiêu chí":"Compare the same criteria") :
            p.reason==="components" ? (vi?"Làm rõ từng thành phần":"Identify the components") :
            p.reason==="flexible" ? (vi?"Linh hoạt cho các nhóm khác nhau":"Flexible grouping") :
            p.shape==="path" ? (vi?"Đọc theo trình tự":"Sequential flow") :
            p.shape==="radial" ? (vi?"Làm nổi bật chủ thể":"Central subject") :
            p.shape==="columns" ? (vi?"Đối chiếu song song":"Side by side") :
            (vi?"Tách rõ từng nhóm":"Distinct sections");
          return <button key={index} type="button" data-testid="design-plan" disabled={locked || active} aria-pressed={active}
            onClick={()=>choose(selection(p))}>
            <span className={css.thumb} data-shape={p.shape} data-portrait={!!size && Number(size.split("x")[0])<Number(size.split("x")[1])}>
              <b style={style?{backgroundImage:"url(/styles/"+style.id+".svg)"}:undefined}>{r.draft?.title}</b>
              {p.blocks.map((block,i)=><span key={block.id} data-large={block.emphasis==="prominent"}>{groups[i]?.heading || groups[i]?.items.find(it=>!it.excluded)?.label}</span>)}
            </span>
            <strong>{layout?.[lang] ?? p.layoutId}</strong>
            <span>{style?.[lang] ?? (vi?"Tự do":"Free")}</span>
            <small>{why}</small>
            {p.dense && !active && <small className={css.warning}>{readingAdvice(p,vi)}</small>}
          </button>;
        })}
      </div>
    </>}
    {picked?.mismatch && <p role="status" className={css.warning}>{vi?"Bố cục này có thể gợi sai quan hệ giữa các ý. Bạn vẫn có thể giữ lựa chọn.":"This layout may suggest unsupported relationships. You can still keep it."}</p>}
    {picked?.styleConflict && <p role="status" className={css.warning}>{vi?"Phong cách và bố cục này ít tương thích. Hệ thống sẽ giảm chi tiết trang trí.":"This style is a weak match. Decoration will be simplified."}</p>}
    {picked?.dense && <p role="status" className={css.warning}>
      {picked.reading?.level==="overloaded" && (vi?"Nguy cơ chữ quá nhỏ. ":"Text may be too small. ")}
      {readingAdvice(picked,vi)}
    </p>}
  </div>;
}
