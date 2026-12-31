import { useId, useState } from "react";
import { ArrowDown, ArrowUp, Check, ChevronDown, Eye, FileText, Plus, Trash2 } from "lucide-react";
import { Modal } from "@/components/common/Modal";
import { Button } from "@/components/ui/button";

import type { Review, Draft, Group, Item } from "./useContentReview";
import { coverageHint, editorialWarnings } from "./editorialWarnings";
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

export function SourceInput({ review: r, locked, children }: Props & { children?: React.ReactNode }) {
  const { vi } = r;
  const briefId = useId();
  const audiences = vi
    ? ["Trẻ em", "Học sinh THPT", "Sinh viên", "Người mới bắt đầu", "Người đi làm", "Chuyên gia", "Công chúng"]
    : ["Children", "High school students", "University students", "Beginners", "Professionals", "Experts", "General public"];
  const goals = vi
    ? ["Cung cấp kiến thức", "Giải thích khái niệm", "Hướng dẫn thực hiện", "So sánh và phân tích", "Định hướng nghề nghiệp", "Nâng cao nhận thức", "Giới thiệu sản phẩm", "Thuyết phục người đọc"]
    : ["Share knowledge", "Explain a concept", "Give instructions", "Compare options", "Explore a career", "Raise awareness", "Introduce a product", "Persuade readers"];
  return <fieldset className={css.editor} disabled={locked || !!r.busy}>
    <div>
      <label htmlFor={briefId + "-audience"}>{vi ? "Đối tượng hướng tới" : "Target audience"} <small>{vi ? "(tuỳ chọn)" : "(optional)"}</small></label>
      <input id={briefId + "-audience"} list={briefId + "-readers"} value={r.audience} maxLength={240}
        placeholder={vi ? "Chọn hoặc nhập người xem" : "Choose or type an audience"} onChange={e => r.setAudience(e.target.value)} />
      <datalist id={briefId + "-readers"}>{audiences.map(a => <option key={a} value={a} />)}</datalist>
    </div>
    <div>
      <label htmlFor={briefId + "-goal"}>{vi ? "Mục tiêu truyền tải" : "Communication goal"} <small>{vi ? "(tuỳ chọn)" : "(optional)"}</small></label>
      <input id={briefId + "-goal"} list={briefId + "-goals"} value={r.goal} maxLength={400}
        placeholder={vi ? "Người xem cần hiểu hoặc làm được gì?" : "What should readers learn or do?"} onChange={e => r.setGoal(e.target.value)} />
      <datalist id={briefId + "-goals"}>{goals.map(g => <option key={g} value={g} />)}</datalist>
    </div>
    <label>{vi ? "Văn bản nguồn (tuỳ chọn)" : "Source text (optional)"}
      <textarea rows={5} value={r.source} maxLength={24000} onChange={e => r.setSource(e.target.value)}
        placeholder={vi ? "Dán tài liệu hoặc số liệu cần giữ nguyên" : "Paste facts or notes to preserve"} />
    </label>
    <label className={css.row}><input type="checkbox" checked={r.sourceOnly} onChange={e => r.setSourceOnly(e.target.checked)} />
      {vi ? "Chỉ dùng trích đoạn nguyên văn từ nguồn (không gọi AI)" : "Only allow verbatim source excerpts (no AI)"}</label>
    {!r.sourceOnly && <label>{vi ? "Ngôn ngữ trên ảnh" : "Image language"}
      <select value={r.language} onChange={e => r.setLanguage(e.target.value === "en" ? "en" : "vi")}>
        <option value="vi">Tiếng Việt</option><option value="en">English</option>
      </select>
    </label>}
    {children}
    {!r.sourceOnly && <label>{vi ? "Mức chi tiết cho AI" : "AI detail level"}
      <select value={r.detail} onChange={e => r.setDetail(e.target.value as Review["detail"])}>
        <option value="brief">{vi ? "Ngắn gọn" : "Brief"}</option>
        <option value="standard">{vi ? "Vừa đủ" : "Standard"}</option>
        <option value="detailed">{vi ? "Chi tiết" : "Detailed"}</option>
      </select>
    </label>}
    {r.error && <p role="alert">{r.error}</p>}
    {r.saved && <p>{r.source.trim()
      ? (vi ? "Khi dùng nguyên văn, chỉ văn bản nguồn được nhập. Dòng đầu là tiêu đề." : "Use the source to import its text directly. The first line is the title.")
      : r.sourceOnly ? (vi ? "Dán văn bản nguồn để tiếp tục." : "Paste your source text to continue.")
      : (vi ? "Nhập chủ đề để AI viết bản nháp. Nếu đã có nội dung, chọn “Dùng nội dung này” để giữ nguyên chữ." : "Enter a topic for AI to draft, or choose “Use this content” to keep your own wording.")}</p>}
    {r.saved ? <div className={css.inputActions}>
      {!r.sourceOnly && <Button type="button" disabled={!r.validInput} onClick={() => void r.run("analyze")}>
        {r.busy === "analyze" ? (vi ? "Đang phân tích…" : "Analyzing…") : r.same ? (vi ? "Tiếp tục chỉnh sửa" : "Continue editing") : (vi ? "Tạo bản nháp với AI" : "Create draft with AI")}
      </Button>}
      <Button type="button" variant={r.sourceOnly ? "default" : "outline"} disabled={!r.validInput} onClick={() => void r.run("import")}>
        {r.busy === "import" ? (vi ? "Đang nhập…" : "Importing…") : r.sameManual ? (vi ? "Tiếp tục chỉnh sửa" : "Continue editing") : r.source.trim() ? (vi ? "Dùng nguyên văn nguồn" : "Use source directly") : (vi ? "Dùng nội dung này" : "Use this content")}
      </Button>
      {r.saved.version > 0 && !r.same && !r.sameManual && <Button type="button" variant="outline" onClick={r.reopen}>{vi ? "Mở lại bản nháp" : "Reopen draft"}</Button>}
    </div> : r.busy === "read"
      ? <p role="status" aria-label={vi ? "Đang tải bản nháp" : "Loading draft"}>{vi ? "Đang tải bản nháp…" : "Loading draft…"}</p>
      : <Button type="button" onClick={() => void r.run("read")}>{vi ? "Thử tải lại" : "Retry loading"}</Button>}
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

const kinds: Record<string, string> = { definition: "Định nghĩa", list: "Danh sách", icon_grid: "Lưới biểu tượng", process: "Quy trình", comparison: "So sánh" };

function included(draft: Draft) {
  return draft.sections.filter(group => !group.excluded &&
    (group.items.length ? group.items.some(item => !item.excluded) : group.heading))
    .map(group => ({ ...group, items: group.items.filter(item => !item.excluded) }));
}

function copyStats(d: Draft) {
  const selected = included(d);
  const count = selected.reduce((n,g) => n + g.items.length,0);
  const labels = [d.title, d.subtitle, ...selected.flatMap(g => [g.heading, ...g.items.flatMap(item => [item.label, item.description])])];
  return { selected, count, length: Array.from(labels.filter(Boolean).join(" ")).length };
}

function MobilePreview({ review }: { review: Review }) {
  const [open, setOpen] = useState(false);
  return <div className={css.mobilePreview}>
    <Button type="button" variant="outline" aria-haspopup="dialog" onClick={() => setOpen(true)}>
      <Eye />{review.vi ? "Xem trước" : "Preview"}
    </Button>
    <Modal open={open} onOpenChange={setOpen} title={review.vi ? "Xem trước nội dung" : "Copy preview"}
      description={review.vi ? "Chỉ hiển thị các ý bạn đã chọn." : "Only selected content is shown."}>
      <ContentPreview review={review} mobile />
    </Modal>
  </div>;
}

export function ReviewEditor({ review: r, locked, onDesign }: Props & { onDesign: () => void }) {
  const { draft: d, vi, sourceOnly } = r;
  const [active, setActive] = useState<number | null>(0);
  const prefix = useId();
  if (!d) return null;
  const change = (patch: Partial<Draft>) => r.update({ ...d, ...patch });
  const sections = (sections: Group[]) => change({ sections });
  const total = d.sections.reduce((n, group) => n + group.items.length, 0);
  const { length, count } = copyStats(d);
  const target = r.saved?.suggestedCharacters?.high ?? r.saved?.targetCharacters ?? 650;
  const hint = !sourceOnly && r.saved?.input.detail !== "brief" && coverageHint(d, vi);
  const issues = r.dirty ? [] : r.saved?.quantityWarnings ?? [];
  const notice = (path: string) => {
    const values = issues.filter(issue => issue.path === path).map(issue => issue.value);
    return values.length > 0 && <p className={css.quantity}>
      {vi ? "Cần đối chiếu " : "Check against source "}<b>{values.join(", ")}</b>
    </p>;
  };
  const field = (name: "title" | "subtitle" | "goal" | "audience", label: string, limit: number) =>
    <label>{label}{name === "title"
      ? <input data-testid="content-title" value={d.title} maxLength={limit} onChange={e => change({ title: e.target.value })} />
      : <textarea rows={2} data-testid={"content-" + name} value={d[name]} maxLength={limit}
          onChange={e => change({ [name]: e.target.value })} />}</label>;
  return <fieldset className={css.editor + " " + css.review} disabled={locked || r.busy === "approve"}>
    <div className={css.toolbar}>
      <Button type="button" size="sm" variant="outline" disabled={r.dirty || !!r.busy}
        onClick={() => { r.reopen(); r.setStep("describe"); }}>{vi ? "Sửa mô tả" : "Edit brief"}</Button>
      <Button type="button" variant="outline" size="sm" onClick={onDesign}>{vi ? "Thiết kế" : "Design"}<ArrowDown /></Button>
      <span role="status" data-testid={!r.error && !r.dirty && !r.busy ? "content-saved" : undefined}>
        {r.error ? (vi ? "Chưa lưu" : "Not saved") : r.dirty ? (vi ? "Đang lưu…" : "Saving…") :
          <><Check size={15} />{vi ? "Đã lưu" : "Saved"}</>}
      </span>
    </div>
    {sourceOnly && <details><summary>{vi ? "Đối chiếu với nguồn" : "Check source"}</summary><p>{r.source}</p></details>}
    {hint && <p className="text-sm text-muted-foreground" data-testid="coverage-hint">{hint}</p>}
    {issues.length > 0 && <aside className={css.quantity} role="status" data-testid="quantity-warning">
      <strong>{vi ? "Kiểm tra số liệu" : "Check these figures"}</strong>
      <p>{vi ? "Chưa đối chiếu được với dữ liệu đầu vào. Bạn có thể sửa hoặc tiếp tục tạo ảnh." :
        "These figures could not be matched to your input. You can edit them or continue generating."}</p>
      <b>{Array.from(new Set(issues.map(issue => issue.value))).join(", ")}</b>
    </aside>}
    {field("title", vi ? "Tiêu đề ảnh" : "Title", 160)}
    {notice("title")}
    {field("subtitle", vi ? "Phụ đề" : "Subtitle", 240)}
    {notice("subtitle")}
    <details><summary>{vi ? "Đối tượng và mục tiêu" : "Audience and goal"}</summary>
      {field("audience", vi ? "Người xem" : "Audience", 240)}
      {field("goal", vi ? "Mục tiêu" : "Goal", 400)}
    </details>
    <div className={css.toolbar}>
      <strong>{vi ? "Nhóm nội dung" : "Content groups"} · {d.sections.length}</strong>
      <Button type="button" size="sm" variant="ghost" disabled={d.sections.length >= 10} onClick={() => {
        setActive(d.sections.length);
        sections([...d.sections, { heading: "", kind: "list", visual: "", items: [] }]);
        requestAnimationFrame(() => {
          const heading = document.getElementById(prefix + "-group-" + d.sections.length + "-heading");
          const settings = heading?.closest("details");
          if (settings) settings.open = true;
          heading?.focus();
        });
      }}><Plus />{vi ? "Thêm nhóm" : "Add group"}</Button>
    </div>
    {d.sections.map((g, i) => {
      const expanded = active === i;
      const warnings = editorialWarnings(g, vi);
      const patch = (changes: Partial<Group>) => sections(d.sections.map((x, n) => n === i ? { ...x, ...changes } : x));
      const items = (items: Item[]) => patch({ items });
      const count = g.excluded ? 0 : g.items.filter(item => !item.excluded).length;
      const id = prefix + "-group-" + i;
      return <div key={i} className={css.group} data-open={expanded} data-excluded={!!g.excluded}>
        <div className={css.head}>
          <input type="checkbox" aria-label={(vi ? "Dùng nhóm " : "Include group ") + (i+1)} checked={!g.excluded} onChange={() => patch({ excluded: !g.excluded })} />
          <button type="button" aria-controls={id} aria-expanded={expanded} onClick={event => {
            setActive(expanded ? null : i);
            const button = event.currentTarget;
            requestAnimationFrame(() => button.scrollIntoView({block:"nearest"}));
          }}>
            <strong>{g.heading || (vi ? "Nhóm " : "Group ") + (i+1)}</strong>
            <span>{count}/{g.items.length} {vi ? "ý" : "items"}</span>
            <ChevronDown size={17} />
          </button>
        </div>
        {issues.some(issue => issue.path.startsWith("sections[" + i + "].")) &&
          <p className={css.quantity}>{vi ? "Nhóm này có số liệu cần đối chiếu" : "Check figures in this group"}</p>}
        {notice("sections[" + i + "].heading")}
        {warnings.length > 0 && <p className="px-3 pb-2 text-sm text-muted-foreground" data-testid="editorial-warning">
          {warnings.join(" · ")}
        </p>}
        <div id={id} hidden={!expanded} className={css.body}>
          <div className={css.settings}>
            <details>
              <summary>{vi ? "Tên nhóm và trình bày" : "Heading and format"}</summary>
              <label>{vi ? "Tên nhóm" : "Heading"}
                <input id={id + "-heading"} maxLength={120} value={g.heading} onChange={e => patch({ heading: e.target.value })} />
              </label>
              <label>{vi ? "Dạng nội dung" : "Format"}
                <select value={g.kind} onChange={e => patch({ kind: e.target.value })}>
                  {Object.entries(kinds).map(([id, text]) => <option key={id} value={id}>{vi ? text : id.replace("_"," ")}</option>)}
                </select>
              </label>
            </details>
            <Order vi={vi} index={i} length={d.sections.length} move={delta => {
              setActive(i + delta);
              sections(moved(d.sections, i, delta));
            }} remove={() => {
              setActive(null);
              sections(d.sections.filter(x => x !== g));
            }} />
          </div>
          <fieldset disabled={g.excluded}>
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
              return <div key={j} className={css.item} data-excluded={!!item.excluded}>
                <div className={css.row}>
                  <input data-testid="content-include" type="checkbox" aria-label={vi ? "Dùng ý" : "Include item"} checked={!item.excluded} onChange={() => update({ excluded: !item.excluded })} />
                  <input data-testid="content-label" aria-label={vi ? "Ý chính" : "Label"} placeholder={vi ? "Ý chính" : "Label"} disabled={item.excluded} value={item.label} maxLength={160} onChange={e => edit({label:e.target.value})} />
                  <small className={css.origin}>{item.origin === "ai" ? "AI" : item.origin === "source" ? (vi ? "Nguồn" : "Source") : (vi ? "Bạn" : "You")}</small>
                  <Order vi={vi} index={j} length={g.items.length} move={delta => items(moved(g.items, j, delta))} remove={() => items(g.items.filter(x => x !== item))} />
                </div>
                {notice("sections[" + i + "].items[" + j + "].label")}
                {!item.excluded && <textarea rows={2} aria-label={vi ? "Diễn giải" : "Detail"} placeholder={vi ? "Diễn giải (tuỳ chọn)" : "Optional detail"} maxLength={320} value={item.description} onChange={e => edit({description:e.target.value})} />}
                {notice("sections[" + i + "].items[" + j + "].description")}
                {item.quote && !item.excluded && <details><summary>{vi ? "Trích dẫn" : "Evidence"}</summary><small>“{item.quote}”</small></details>}
              </div>;
            })}
            <Button type="button" variant="ghost" size="sm" disabled={total >= 48} onClick={() => items([...g.items, { label: "", description: "", origin: sourceOnly ? "source" : "user", quote: "" }])}><Plus />{vi ? "Thêm ý" : "Add item"}</Button>
          </fieldset>
        </div>
      </div>;
    })}
    {!!d.missing.length && <aside>{vi ? "Cần bổ sung, không in" : "Missing, excluded from print"}<ul>{d.missing.map((v,i) => <li key={i}>{v}</li>)}</ul></aside>}
    {(length > target || count > 19) && <aside role="status" data-testid="copy-density">
      {vi ? `Đã chọn ${count} ý, ${length} ký tự. Chữ có thể nhỏ khi xem toàn ảnh. Kiểm tra độ dễ đọc trong phần thiết kế bên dưới.`
        : `${count} items, ${length} characters. Text may appear small at full-page scale. Check the design assessment below.`}
    </aside>}
    <div className={css.actions}>
      {r.error && <p role="alert">{r.error}</p>}
      {r.error && r.dirty && <Button type="button" variant="outline" onClick={r.retry}>{vi ? "Thử lưu lại" : "Retry save"}</Button>}
      <MobilePreview review={r} />
      <Button type="button" onClick={onDesign}>{vi ? "Xem thiết kế" : "View design"}<ArrowDown /></Button>
    </div>
  </fieldset>;
}



export function ContentPreview({ review: r, design, mobile }: { review: Review; design?: string; mobile?: boolean }) {
  const d = r.draft;
  if (!d) return null;
  const { selected, count, length } = copyStats(d);
  const range = r.saved?.suggestedCharacters;
  const explained = selected.reduce((sum, g) => sum + g.items.filter(i => i.description.trim()).length, 0);
  return <div className={css.preview} data-testid="content-preview">
    {!mobile && <h3><FileText size={17} />{r.vi ? "Xem trước nội dung" : "Copy preview"}</h3>}
    <div className={css.stats} aria-live="polite">
      {selected.length} {r.vi ? "nhóm" : "groups"} · {count} {r.vi ? "ý" : "items"} · {length.toLocaleString(r.vi ? "vi-VN" : "en-US")} {r.vi ? "ký tự" : "characters"}
      <div>{explained}/{count} {r.vi ? "ý có diễn giải" : "items with detail"}
        {range?.low && !r.sourceOnly ? <span> · {r.vi ? "Tham khảo" : "Suggested"} {range.low}–{range.high} {r.vi ? "ký tự" : "characters"}</span> : null}
      </div>
    </div>
    {design && <small className={css.selection}>{design}</small>}
    <article>
      <header><h2>{d.title}</h2>{d.subtitle && <p>{d.subtitle}</p>}</header>
      {selected.map((g,i) => <section key={i}>
        {g.heading && <h3>{g.heading}</h3>}
        {g.items.map((item,j) => <div key={j} className={css.line}>
          {g.kind === "process" && <span>{j+1}</span>}
          <p><strong>{item.label}</strong>{item.description && <> {item.label && "— "}{item.description}</>}</p>
        </div>)}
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
