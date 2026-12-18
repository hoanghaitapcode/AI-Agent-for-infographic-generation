import { useState, type ReactNode } from "react";
import { Download, Save, Undo2, Redo2, Type, Layers, Lock, LockOpen } from "lucide-react";
import { Button } from "@/components/ui/button";
import type { DocumentSpec, TextElement } from "@/features/editor/types";
import type { Renderer, usePosterPreview } from "./usePosterPreview";
import type { useLayerHistory } from "./useLayerHistory";
import { editLayer, type LayerCommand } from "./layerCommands";
import { CanvasTools } from "./CanvasTools";
import { hasLocks } from "./model";
import styles from "./poster.module.css";

type Props = {
  vi: boolean; spec: DocumentSpec; disabled: boolean; preview: ReturnType<typeof usePosterPreview>;
  renderer: Renderer; setRenderer: (mode: Renderer) => void; edits: ReturnType<typeof useLayerHistory>;
  pendingUnlock: boolean; compositionControls?: ReactNode; onSave: () => void; saved: boolean; canSave: boolean;
};

export function PosterPreview({ vi, spec, disabled, preview, renderer, setRenderer, edits, pendingUnlock, onSave, saved, canSave, compositionControls }: Props) {
  const [selection, select] = useState("poster-title");
  const [notice, setNotice] = useState("");
  const fields = spec.elements.filter((el): el is TextElement => el.kind === "text");
  const selected = fields.find(el => el.id === selection) ?? fields[0];
  const { width, height } = spec.canvas;
  const blocked = disabled || pendingUnlock;
  const locked = selected && Object.values(selected.locks).some(Boolean);
  function command(action: LayerCommand) {
    if (blocked) return;
    const result = editLayer(spec, selected?.id ?? "", action, vi);
    if (result.spec === spec) {
      setNotice(vi ? "Không thể thay đổi thứ tự hoặc xóa lớp nếu ảnh hưởng đến lớp bị khóa." : "This change would affect a locked layer.");
      return;
    }
    setNotice("");
    select(result.selectedId);
    edits.change(result.spec);
  }
  function update(layer: TextElement) {
    edits.change({ ...spec, elements: spec.elements.map(el => el.id === layer.id ? layer : el) });
  }
  const format = (style: Partial<TextElement["style"]>) => update({ ...selected, style: { ...selected.style, ...style } });
  return <>
    <div className={styles.toolbar}>
      <div className={styles.switcher} role="group" aria-label={vi ? "Cách dựng" : "Renderer"}>
        {(["Canvas", "HTML/CSS"] as const).map(mode => <button key={mode} type="button" disabled={blocked} aria-pressed={mode === renderer}
          onClick={() => setRenderer(mode)}>{mode}</button>)}
      </div>
      <span>{width} × {height}</span>
    </div>
    {compositionControls}
    <div className={styles.toolbar}>
      <Button size="sm" variant="outline" disabled={blocked || spec.elements.length >= 500} onClick={() => command("add")}>
        <Type />{vi ? "Thêm chữ" : "Add text"}
      </Button>
      <div className={styles.row}>
        <Button size="sm" variant="ghost" disabled={blocked || hasLocks(spec) || spec.elements.length <= 1}
          onClick={() => edits.change({ ...spec, elements: spec.elements.slice(0, 1) })}>{vi ? "Chỉ giữ nền" : "Keep background only"}</Button>
        <Button variant="outline" size="icon" aria-label={vi ? "Hoàn tác" : "Undo"} title={vi ? "Hoàn tác" : "Undo"}
          disabled={disabled || !edits.canUndo} onClick={edits.undo}><Undo2 /></Button>
        <Button variant="outline" size="icon" aria-label={vi ? "Làm lại" : "Redo"} title={vi ? "Làm lại" : "Redo"}
          disabled={disabled || !edits.canRedo} onClick={edits.redo}><Redo2 /></Button>
      </div>
    </div>
    <div className={styles.page} style={{ aspectRatio: width / height, background: spec.canvas.backgroundColor }}>
      {/* eslint-disable-next-line @next/next/no-img-element */}
      {preview.url && <img src={preview.url} draggable={false} alt={vi ? "Bản xem trước có chữ" : "Editable poster preview"} />}
      <CanvasTools spec={spec} vi={vi} disabled={blocked} selectedId={selected?.id ?? ""} select={select}
        onChange={edits.change} onGesture={edits.gesture} onCommand={command} />
    </div>
    {pendingUnlock && <p role="status">{vi ? "Lưu phiên bản để hoàn tất mở khóa trước khi chỉnh sửa." : "Save the revision to finish unlocking before editing."}</p>}
    {notice && <p role="status">{notice}</p>}
    {preview.error === "overflow" && <p role="alert">{vi ? "Chữ tràn khung. Rút ngắn, giảm cỡ chữ hoặc dàn lại khung." : "Text overflows. Shorten it, reduce the size or refit the layout."}</p>}
    {preview.error === "render" && <p role="alert">{vi ? "Không dựng được ảnh." : "Rendering failed."} <Button size="sm" variant="outline" onClick={preview.retry}>{vi ? "Thử lại" : "Retry"}</Button></p>}
    <div className={styles.toolbar}>
      <Button type="button" disabled={disabled || !preview.ready || saved || !canSave} onClick={onSave}><Save />{vi ? saved ? "Đã lưu" : "Lưu vào thiết kế" : saved ? "Saved" : "Save design"}</Button>
      {preview.ready && <Button asChild variant="outline"><a href={preview.url} download={`infocraft-${renderer === "Canvas" ? "canvas" : "html"}.png`}><Download />{vi ? "Xuất PNG" : "Export PNG"}</a></Button>}
    </div>
    {!selected ? <p>{vi ? "Chọn Thêm chữ để tự đặt chữ lên nền hoặc Hoàn tác để khôi phục các lớp." : "Add text to place it on the background, or undo to restore the layers."}</p> : <>
      <div className={styles.layerPicker}>
        <Layers size={18} aria-hidden />
        <select aria-label={vi ? "Lớp chữ" : "Text layer"} value={selected.id} onChange={e => select(e.target.value)}>
          {[...fields].reverse().map((el, i) => <option key={el.id} value={el.id}>{fields.length - i} · {el.text.slice(0, 60) || (vi ? "Trống" : "Empty")}{el.locks.content ? " 🔒" : ""}</option>)}
        </select>
        <Button variant="outline" size="icon" disabled={blocked} onClick={() => command("lock")}
          aria-label={locked ? vi ? "Mở khóa lớp đã chọn" : "Unlock selected layer" : vi ? "Khóa lớp đã chọn" : "Lock selected layer"}>
          {locked ? <Lock /> : <LockOpen />}
        </Button>
      </div>
      <fieldset disabled={blocked || selected.locks.content} className={styles.stack}>
        <label>{vi ? "Chữ đang chọn" : "Selected text"}<textarea rows={2} maxLength={5000} value={selected.text}
          onChange={e => update({ ...selected, text: e.target.value })} /></label>
        <div className={styles.row}>
          <label>{vi ? "Phông toàn trang" : "Page font"}<select disabled={fields.some(el => el.locks.content)} value={spec.theme.fontFamily}
            onChange={e => edits.change({ ...spec, theme: { ...spec.theme, fontFamily: e.target.value } })}>
            {["Arial", "Georgia", "Trebuchet MS"].map(font => <option key={font}>{font}</option>)}
          </select></label>
          <label>{vi ? "Cỡ chữ" : "Size"}<input type="number" min={1} max={512} value={selected.style.fontSize} onChange={e => format({ fontSize: Math.max(1, Math.min(512, Number(e.target.value))) })} /></label>
          <label>{vi ? "Màu" : "Color"}<input type="color" value={selected.style.color.slice(0, 7)} onChange={e => format({ color: e.target.value })} /></label>
          <label>{vi ? "Căn chữ" : "Align"}<select value={selected.style.textAlign} onChange={e => format({ textAlign: e.target.value as TextElement["style"]["textAlign"] })}>
            <option value="left">{vi ? "Trái" : "Left"}</option><option value="center">{vi ? "Giữa" : "Center"}</option><option value="right">{vi ? "Phải" : "Right"}</option>
          </select></label>
        </div>
        <div className={styles.row}>
          <label>{vi ? "Độ đậm" : "Weight"}<select value={selected.style.fontWeight} onChange={e => format({ fontWeight: e.target.value as TextElement["style"]["fontWeight"] })}>
            <option value="400">{vi ? "Thường" : "Regular"}</option><option value="500">Medium</option>
            <option value="600">SemiBold</option><option value="700">{vi ? "Đậm" : "Bold"}</option>
          </select></label>
          <label>{vi ? "Góc xoay (°)" : "Rotation (°)"}<input type="number" min={-360} max={360} disabled={selected.locks.position}
            value={selected.frame.rotation ?? 0} onChange={e => update({ ...selected, frame: { ...selected.frame, rotation: Math.max(-360, Math.min(360, Number(e.target.value))) } })} /></label>
          <label>{vi ? "Độ hiện (%)" : "Opacity (%)"}<input type="number" min={0} max={100}
            value={Math.round((selected.frame.opacity ?? 1) * 100)} onChange={e => update({ ...selected, frame: { ...selected.frame, opacity: Math.max(0, Math.min(100, Number(e.target.value))) / 100 } })} /></label>
        </div>
      </fieldset>
      <p>{vi ? "Kéo chữ để căn theo đường gióng. Giữ Alt để di chuyển tự do. Dùng phím mũi tên để di chuyển, Shift + mũi tên để đổi kích thước." : "Drag to snap to guides. Hold Alt to move freely. Arrow keys move text, Shift + arrows resize it."}</p>
    </>}
  </>;
}
