import { useRef, useState, type ReactNode } from "react";
import { Download, Save } from "lucide-react";
import { Button } from "@/components/ui/button";
import type { Frame, DocumentSpec, TextElement } from "@/features/editor/types";
import type { Renderer, usePosterPreview } from "./usePosterPreview";
import styles from "./poster.module.css";

type Props = {
  vi: boolean; spec: DocumentSpec; disabled: boolean; preview: ReturnType<typeof usePosterPreview>;
  renderer: Renderer; setRenderer: (mode: Renderer) => void; onChange: (spec: DocumentSpec) => void;
  compositionControls?: ReactNode; onSave: () => void; saved: boolean; canSave: boolean;
};

export function PosterPreview({ vi, spec, disabled, preview, renderer, setRenderer, onChange, onSave, saved, canSave, compositionControls }: Props) {
  const [selection, select] = useState("poster-title");
  const fields = spec.elements.filter((el): el is TextElement => el.kind === "text");
  const selected = fields.find(el => el.id === selection) ?? fields[0];
  const { width, height } = spec.canvas;
  const drag = useRef<{ x: number; y: number; scale: number; layer: TextElement; resize: boolean } | null>(null);
  function update(layer: TextElement) {
    onChange({ ...spec, elements: spec.elements.map(el => el.id === layer.id ? layer : el) });
  }
  function move(layer: TextElement, dx: number, dy: number, resize: boolean) {
    const f = layer.frame;
    const clamp = (n: number, max: number, min = 0) => Math.min(max, Math.max(min, Math.round(n)));
    const frame: Frame = resize
      ? { ...f, width: clamp(f.width + dx, width - f.x, 20), height: clamp(f.height + dy, height - f.y, 20) }
      : { ...f, x: clamp(f.x + dx, width - f.width), y: clamp(f.y + dy, height - f.height) };
    if (!disabled && !(resize ? layer.locks.size : layer.locks.position)) update({ ...layer, frame });
  }
  const format = (style: Partial<TextElement["style"]>) => update({ ...selected, style: { ...selected.style, ...style } });
  return <>
    <div className={styles.toolbar}>
      <div className={styles.switcher} role="group" aria-label={vi ? "Cách dựng" : "Renderer"}>
        {(["Canvas", "HTML/CSS"] as const).map(mode => <button key={mode} type="button" disabled={disabled} aria-pressed={mode === renderer}
          onClick={() => setRenderer(mode)}>{mode}</button>)}
      </div>
      <span>1080 × 1350</span>
    </div>
    {compositionControls}
    <div className={styles.page} style={{ aspectRatio: width / height, background: spec.canvas.backgroundColor }}>
      {/* The same immutable PNG is displayed and downloaded. */}
      {/* eslint-disable-next-line @next/next/no-img-element */}
      {preview.url && <img src={preview.url} alt={vi ? "Bản xem trước có chữ" : "Editable poster preview"} />}
      {fields.map(el => <button key={el.id} type="button" disabled={disabled} className={styles.region}
        aria-pressed={selected.id === el.id} aria-label={el.text || el.id}
        style={{ left: el.frame.x / width * 100 + "%", top: el.frame.y / height * 100 + "%",
          width: el.frame.width / width * 100 + "%", height: el.frame.height / height * 100 + "%" }}
        onClick={() => select(el.id)}
        onPointerDown={event => {
          if (event.button !== 0) return;
          select(el.id);
          event.currentTarget.setPointerCapture(event.pointerId);
          drag.current = { x: event.clientX, y: event.clientY, layer: el, resize: event.target !== event.currentTarget,
            scale: width / event.currentTarget.parentElement!.getBoundingClientRect().width };
        }}
        onLostPointerCapture={() => { drag.current = null; }}
        onPointerMove={event => {
          const d = drag.current;
          if (d && d.layer.id === el.id && event.currentTarget.hasPointerCapture(event.pointerId))
            move(d.layer, (event.clientX - d.x) * d.scale, (event.clientY - d.y) * d.scale, d.resize);
        }}
        onKeyDown={event => {
          const delta: Record<string, number[]> = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] };
          const direction = delta[event.key];
          if (direction) { event.preventDefault(); move(el, direction[0], direction[1], event.shiftKey); }
        }}>
        {selected.id === el.id && !el.locks.size && <span aria-hidden="true" />}
      </button>)}
    </div>
    {preview.error === "overflow" && <p role="alert">{vi ? "Chữ tràn khung. Rút ngắn, giảm cỡ chữ hoặc dàn lại khung." : "Text overflows. Shorten it, reduce the size or refit the layout."}</p>}
    {preview.error === "render" && <p role="alert">{vi ? "Không dựng được ảnh." : "Rendering failed."} <Button size="sm" variant="outline" onClick={preview.retry}>{vi ? "Thử lại" : "Retry"}</Button></p>}
    <div className={styles.toolbar}>
      <Button type="button" disabled={disabled || !preview.ready || saved || !canSave} onClick={onSave}><Save />{vi ? saved ? "Đã lưu" : "Lưu vào thiết kế" : saved ? "Saved" : "Save design"}</Button>
      {preview.ready && <Button asChild variant="outline"><a href={preview.url} download={`infocraft-${renderer === "Canvas" ? "canvas" : "html"}.png`}><Download />{vi ? "Xuất PNG" : "Export PNG"}</a></Button>}
    </div>
    <p>{vi ? "Chọn chữ để sửa. Kéo góc để đổi kích thước. Dùng phím mũi tên để di chuyển, giữ Shift để đổi kích thước." : "Select text to edit. Drag the corner to resize. Arrow keys move the frame, Shift + arrows resize."}</p>
    <fieldset disabled={disabled || selected.locks.content} className={styles.stack}>
      <label>{vi ? "Chữ đang chọn" : "Selected text"}<textarea rows={2} maxLength={5000} value={selected.text}
        onChange={e => update({ ...selected, text: e.target.value })} /></label>
      <div className={styles.row}>
        <label>{vi ? "Phông toàn trang" : "Page font"}<select value={spec.theme.fontFamily} onChange={e => onChange({ ...spec, theme: { ...spec.theme, fontFamily: e.target.value } })}>
          {["Arial", "Georgia", "Trebuchet MS"].map(font => <option key={font}>{font}</option>)}
        </select></label>
        <label>{vi ? "Cỡ chữ" : "Size"}<input type="number" min={1} max={512} value={selected.style.fontSize} onChange={e => format({ fontSize: Math.max(1, Math.min(512, Number(e.target.value))) })} /></label>
        <label>{vi ? "Màu" : "Color"}<input type="color" value={selected.style.color.slice(0, 7)} onChange={e => format({ color: e.target.value })} /></label>
        <label>{vi ? "Căn chữ" : "Align"}<select value={selected.style.textAlign} onChange={e => format({ textAlign: e.target.value as TextElement["style"]["textAlign"] })}>
          <option value="left">{vi ? "Trái" : "Left"}</option><option value="center">{vi ? "Giữa" : "Center"}</option><option value="right">{vi ? "Phải" : "Right"}</option>
        </select></label>
      </div>
    </fieldset>
  </>;
}
