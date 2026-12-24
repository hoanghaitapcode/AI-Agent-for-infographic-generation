import { useState } from "react";
import { ArrowDown, ArrowUp, Plus, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import type { ImageLayout } from "@/features/images/api";
import type { Review, Draft, Group, Item } from "./useContentReview";
import css from "./contentReview.module.css";

type Props = { review: Review; locked: boolean };

export function ReviewMode({ review: r, locked }: Props) {
  const quick = r.step === "quick";
  return <div className={css.mode}>
    <button type="button" aria-pressed={quick} disabled={locked || !!r.busy || r.dirty}
      onClick={() => r.setStep("quick")}>{r.vi ? "Tạo nhanh" : "Quick"}</button>
    <button type="button" aria-pressed={!quick} disabled={locked || !!r.busy || r.dirty}
      onClick={() => quick && r.start()}>{r.vi ? "Duyệt nội dung trước" : "Review content first"}</button>
  </div>;
}

export function SourceInput({ review: r, locked }: Props) {
  const { vi } = r;
  return <fieldset className={css.editor} disabled={locked || !!r.busy}>
    <label>{vi ? "Văn bản nguồn (tuỳ chọn)" : "Source text (optional)"}
      <textarea rows={5} value={r.source} maxLength={24000} onChange={e => r.setSource(e.target.value)}
        placeholder={vi ? "Dán tài liệu hoặc số liệu cần giữ nguyên" : "Paste facts or notes to preserve"} />
    </label>
    <label className={css.row}><input type="checkbox" checked={r.sourceOnly} onChange={e => r.setSourceOnly(e.target.checked)} />
      {vi ? "Chỉ trích nguyên văn từ nguồn" : "Use only verbatim excerpts from the source"}</label>
    {!r.sourceOnly && <label>{vi ? "Ngôn ngữ trên ảnh" : "Image language"}
      <select value={r.language} onChange={e => r.setLanguage(e.target.value === "en" ? "en" : "vi")}>
        <option value="vi">Tiếng Việt</option><option value="en">English</option>
      </select>
    </label>}
    <p>{vi ? "AI phân tích một lần. Bạn duyệt từng ý trước khi tạo ảnh." : "One analysis. Review individual items before generation."}</p>
    {r.saved ? <>
      <Button type="button" disabled={!r.validInput} onClick={() => void r.run("analyze")}>
        {r.busy ? (vi ? "Đang phân tích…" : "Analyzing…") : r.same ? (vi ? "Tiếp tục chỉnh sửa" : "Continue editing") : (vi ? "Tạo bản nháp" : "Create draft")}
      </Button>
      {r.saved.version > 0 && <Button type="button" variant="outline" onClick={r.reopen}>{vi ? "Mở lại bản nháp" : "Reopen draft"}</Button>}
    </> : <Button type="button" onClick={() => void r.run("read")}>{vi ? "Tải bản nháp" : "Load draft"}</Button>}
  </fieldset>;
}

function moved<T>(values: T[], i: number, delta: number) {
  const next = values.slice();
  next.splice(i + delta, 0, ...next.splice(i, 1));
  return next;
}

function Order({ index, length, move, remove, vi }: { index: number; length: number; move: (delta: number) => void; remove: () => void; vi: boolean }) {
  return <span className={css.order}>
    <button type="button" aria-label={vi ? "Chuyển lên" : "Move up"} disabled={!index} onClick={() => move(-1)}><ArrowUp /></button>
    <button type="button" aria-label={vi ? "Chuyển xuống" : "Move down"} disabled={index === length - 1} onClick={() => move(1)}><ArrowDown /></button>
    <button type="button" aria-label={vi ? "Xóa" : "Remove"} onClick={remove}><Trash2 /></button>
  </span>;
}

const kinds = { definition: "Định nghĩa", list: "Danh sách", icon_grid: "Lưới biểu tượng", process: "Quy trình", comparison: "So sánh" };

export function ReviewEditor({ review: r, locked }: Props) {
  const { draft: d, vi, sourceOnly } = r;
  if (!d) return null;
  const change = (patch: Partial<Draft>) => r.update({ ...d, ...patch });
  const sections = (sections: Group[]) => change({ sections });
  const total = d.sections.reduce((n, group) => n + group.items.length, 0);
  const field = (name: "title" | "subtitle" | "hero" | "goal" | "audience", label: string, limit: number) =>
    <label>{label}<input data-testid={"content-" + name} value={d[name]} maxLength={limit}
      onChange={e => change({ [name]: e.target.value })} /></label>;
  return <fieldset className={css.editor} disabled={locked || r.busy === "approve"}>
    <div className={css.row}>
      <Button type="button" size="sm" variant="outline" disabled={r.dirty || !!r.busy}
        onClick={() => { r.reopen(); r.setStep("describe"); }}>{vi ? "Sửa mô tả" : "Edit brief"}</Button>
      <small role="status" data-testid={!r.dirty && !r.busy ? "content-saved" : undefined}>
        {r.error ? "" : r.dirty ? (vi ? "Đang lưu…" : "Saving…") : (vi ? "Đã lưu" : "Saved")}
      </small>
    </div>
    {sourceOnly && <details><summary>{vi ? "Đối chiếu với nguồn" : "Check source"}</summary><p>{r.source}</p></details>}
    {field("title", vi ? "Tiêu đề ảnh" : "Title", 160)}
    {field("subtitle", vi ? "Phụ đề" : "Subtitle", 240)}
    <details><summary>{vi ? "Đối tượng và minh họa" : "Audience and artwork"}</summary>
      {field("audience", vi ? "Người xem" : "Audience", 240)}
      {field("goal", vi ? "Mục tiêu" : "Goal", 400)}
      {field("hero", vi ? "Hình chính" : "Hero illustration", 600)}
    </details>
    {d.sections.map((g, i) => {
      const patch = (changes: Partial<Group>) => sections(d.sections.map((x, n) => n === i ? { ...x, ...changes } : x));
      const items = (items: Item[]) => patch({ items });
      return <div key={i} className={css.group}>
        <div className={css.row}>
          <input type="checkbox" aria-label={vi ? "Dùng nhóm" : "Include group"} checked={!g.excluded} onChange={() => patch({ excluded: !g.excluded })} />
          <input placeholder={vi ? "Tên nhóm" : "Heading"} aria-label={vi ? "Tên nhóm" : "Heading"} maxLength={120} value={g.heading} onChange={e => patch({ heading: e.target.value })} />
          <Order vi={vi} index={i} length={d.sections.length} move={delta => sections(moved(d.sections, i, delta))} remove={() => sections(d.sections.filter(x => x !== g))} />
        </div>
        <fieldset disabled={g.excluded}>
          <details><summary>{vi ? "Cách trình bày" : "Presentation"}</summary>
            <select aria-label={vi ? "Dạng nội dung" : "Format"} value={g.kind} onChange={e => patch({ kind: e.target.value })}>
              {Object.entries(kinds).map(([id, text]) => <option key={id} value={id}>{vi ? text : id.replace("_"," ")}</option>)}
            </select>
            <input aria-label={vi ? "Minh họa" : "Illustration"} placeholder={vi ? "Minh họa" : "Illustration"} maxLength={400} value={g.visual} onChange={e => patch({ visual: e.target.value })} />
          </details>
          {g.items.map((item, j) => {
            const update = (changes: Partial<Item>) => items(g.items.map((x, n) => n === j ? { ...x, ...changes } : x));
            const edit = (changes: Partial<Item>) => {
              const {label,description} = {...item,...changes};
              const start = r.source.indexOf(label);
              const end = r.source.indexOf(description, start + label.length);
              const quote = !sourceOnly ? "" : item.quote.includes(label) && item.quote.includes(description) ? item.quote :
                start >= 0 && end >= 0 ? r.source.slice(start, end + description.length) : label;
              update({...changes,origin: sourceOnly ? "source" : "user",quote});
            };
            return <div key={j} className={css.item}>
              <div className={css.row}>
                <input data-testid="content-include" type="checkbox" aria-label={vi ? "Dùng ý" : "Include item"} checked={!item.excluded} onChange={() => update({ excluded: !item.excluded })} />
                <small>{item.origin === "ai" ? "AI" : item.origin === "source" ? (vi ? "Nguồn" : "Source") : (vi ? "Bạn" : "You")}</small>
                <Order vi={vi} index={j} length={g.items.length} move={delta => items(moved(g.items, j, delta))} remove={() => items(g.items.filter(x => x !== item))} />
              </div>
              <input data-testid="content-label" aria-label={vi ? "Ý chính" : "Label"} disabled={item.excluded} value={item.label} maxLength={160} onChange={e => edit({label:e.target.value})} />
              <textarea rows={2} disabled={item.excluded} aria-label={vi ? "Diễn giải" : "Detail"} placeholder={vi ? "Diễn giải (tuỳ chọn)" : "Optional detail"} maxLength={320} value={item.description} onChange={e => edit({description:e.target.value})} />
              {item.quote && <small>“{item.quote}”</small>}
            </div>;
          })}
          <Button type="button" variant="ghost" size="sm" disabled={total >= 48} onClick={() => items([...g.items, { label: "", description: "", origin: sourceOnly ? "source" : "user", quote: "" }])}><Plus />{vi ? "Thêm ý" : "Add item"}</Button>
        </fieldset>
      </div>;
    })}
    <Button type="button" variant="outline" disabled={d.sections.length >= 10} onClick={() => sections([...d.sections, {heading:"",kind:"list",visual:"",items:[]}])}><Plus />{vi ? "Thêm nhóm" : "Add group"}</Button>
    {!!d.missing.length && <aside>{vi ? "Cần bổ sung, không in" : "Missing, excluded from print"}<ul>{d.missing.map((v,i) => <li key={i}>{v}</li>)}</ul></aside>}
    {r.error && r.dirty && <Button type="button" variant="outline" onClick={r.retry}>{vi ? "Thử lưu lại" : "Retry save"}</Button>}
    <Button type="button" disabled={!d.title.trim() || !!r.busy || r.dirty} onClick={() => void r.run("approve")}>{vi ? "Duyệt & chọn thiết kế" : "Approve & choose design"}</Button>
  </fieldset>;
}

export function DesignHint({ review: r, locked, layouts, choose }: Props & { layouts?: ImageLayout[]; choose: (id:string) => void }) {
  const groups = r.draft?.sections.filter(g => !g.excluded) ?? [];
  const id = groups.length === 1 && groups[0].kind === "process" ? "linear-progression" :
    groups.length === 1 && groups[0].kind === "comparison" ? "binary-comparison" : groups.length > 1 ? "bento-grid" : "hub-spoke";
  const layout = layouts?.find(x => x.id === id);
  return <div className={css.row}>
    <Button type="button" disabled={locked} variant="outline" size="sm" onClick={() => r.setStep("review")}>{r.vi ? "Sửa nội dung" : "Edit content"}</Button>
    {layout && <Button type="button" disabled={locked} variant="ghost" size="sm" onClick={() => choose(id)}>{r.vi ? "Gợi ý · " + layout.vi : "Try " + layout.en}</Button>}
  </div>;
}

export function ContentPreview({ review: r, design }: { review: Review; design: string }) {
  const d = r.draft;
  if (!d) return null;
  const selected = d.sections.filter(g => !g.excluded && (g.items.length ? g.items.some(item => !item.excluded) : g.heading))
    .map(g => ({...g, items:g.items.filter(x => !x.excluded)}));
  const count = selected.reduce((n,g) => n + g.items.length,0);
  return <div className={css.preview}>
    <p>{r.vi ? "Xem trước nội dung" : "Copy preview"} · {count} {r.vi ? "ý" : "items"}</p>
    {r.step === "design" && <small>{design}</small>}
    <article>
      <h2>{d.title}</h2><p>{d.subtitle}</p>
      {selected.map((g,i) => <section key={i}><h3>{g.heading}</h3>
        {g.items.map((item,j) => <p key={j}><strong>{g.kind === "process" && (j+1)+". "}{item.label}</strong> {item.description}</p>)}
      </section>)}
    </article>
  </div>;
}

export function ModelPrompt({ text, vi }: { text: string; vi: boolean }) {
  const [open,setOpen] = useState(false);
  return <div className={css.editor}>
    <Button type="button" size="sm" variant="outline" aria-expanded={open} onClick={() => setOpen(!open)}>{vi ? "Xem prompt gửi model" : "View model prompt"}</Button>
    {open && <pre data-testid="content-compiled">{text}</pre>}
  </div>;
}
