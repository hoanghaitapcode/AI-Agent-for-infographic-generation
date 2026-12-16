"use client";

import Image from "next/image";
import { useLocale } from "next-intl";
import { useRef, useState } from "react";
import { Modal } from "@/components/common/Modal";
import { Button } from "@/components/ui/button";
import type { VisualStyle } from "@/features/images/api";
import css from "./StylePicker.module.css";

const normalize = (text: string) => text.toLowerCase().normalize("NFD").replace(/\p{M}/gu, "").replaceAll("đ", "d").replaceAll("-", " ").trim();

export function StylePicker({ options, value, layout, disabled, batch, onChange }: {
  options?: VisualStyle[];
  value?: string;
  layout?: string;
  disabled: boolean;
  batch?: boolean;
  onChange: (value?: string) => void;
}) {
  const vi = useLocale() === "vi";
  const opener = useRef<HTMLButtonElement>(null);
  const [open, setOpen] = useState(false);
  const [pending, setPending] = useState<string>();
  const [query, search] = useState("");
  const [group, filter] = useState(0);
  if (!options?.length) {
    if (!value) return null;
    return <div className={css.row}>
      <small>{vi ? "Phong cách đã lưu hiện không khả dụng" : "Saved style unavailable"} · {value}</small>
      {!batch && <Button type="button" variant="outline" disabled={disabled} onClick={() => onChange(undefined)}>
        {vi ? "Bỏ phong cách" : "Clear style"}
      </Button>}
    </div>;
  }

  const groups = vi ? ["Tất cả", "Thủ công", "Lớp học", "Đồ chơi & 3D", "Sơ đồ", "Đồ họa"]
    : ["All", "Craft", "Classroom", "Toys & 3D", "Diagrams", "Graphics"];
  const title = batch ? (vi ? "Phong cách cho mọi trang" : "Style for all pages") : (vi ? "Phong cách" : "Style");
  const free = batch ? (vi ? "Theo dàn ý" : "Use outline") : (vi ? "Tự do" : "Free");
  const note = vi ? "Mẫu có sẵn, không gọi AI. Ảnh tạo ra có thể khác mẫu." : "Examples only. Browsing is free. Generated images may differ.";
  const name = (item: VisualStyle) => vi ? item.vi : item.en;
  const active = options.find(item => item.id === value);
  const selected = options.find(item => item.id === pending);
  const quick = [...options].sort((a, b) => Number(b.recommendedLayout === layout) - Number(a.recommendedLayout === layout)).slice(0, 3);
  if (active && !quick.includes(active)) quick[quick.length - 1] = active;
  const visible = options.filter(item => (!group || item.group === group) && normalize(item.vi + " " + item.en).includes(normalize(query)));
  const card = (item: VisualStyle, gallery = false) => (
    <button type="button" key={item.id} disabled={disabled} className={css.tile} aria-label={name(item)}
      aria-pressed={item.id === (gallery ? pending : value)}
      onClick={() => gallery ? setPending(item.id) : onChange(item.id)}>
      <Image src={`/styles/${item.id}.svg`} alt="" width={480} height={255} unoptimized />
      <span>{name(item)}</span>
    </button>
  );
  return <section className={css.picker} aria-label={title}>
    <div className={css.row}><strong>{title}</strong>
      <button type="button" ref={opener} disabled={disabled} aria-haspopup="dialog"
        onClick={() => { setPending(value); search(""); filter(0); setOpen(true); }}>
        {vi ? "Xem tất cả" : "View all"} ({options.length})
      </button>
    </div>
    <div className={css.grid}>{quick.map(item => card(item))}</div>
    <div className={css.row}>
      <button type="button" disabled={disabled} aria-pressed={!value} onClick={() => onChange(undefined)}>{free}</button>
      <small>{note}</small>
    </div>
    {value && !active && <p role="alert">{vi ? "Phong cách không khả dụng" : "Unavailable style"} · {value}</p>}
    <Modal open={open} onOpenChange={setOpen} returnFocusRef={opener}
      title={vi ? "Thư viện phong cách" : "Style gallery"} description={note}
      footer={<div className={css.row}><strong>{selected ? name(selected) : free}</strong>
        <Button type="button" variant="outline" onClick={() => setOpen(false)}>{vi ? "Hủy" : "Cancel"}</Button>
        <Button type="button" disabled={disabled || !selected} onClick={() => { onChange(pending); setOpen(false); }}>{vi ? "Áp dụng" : "Apply"}</Button>
      </div>}>
      <div className={css.tools}>
        <input type="search" aria-label={vi ? "Tìm phong cách" : "Search styles"} placeholder={vi ? "Tìm phong cách…" : "Search styles…"} value={query} onChange={e => search(e.target.value)} />
        <select aria-label={vi ? "Nhóm" : "Group"} value={group} onChange={e => filter(Number(e.target.value))}>
          {groups.map((label, index) => <option key={label} value={index}>{label}</option>)}
        </select>
      </div>
      <div className={css.gallery}>{visible.map(item => card(item, true))}</div>
      {!visible.length && <button type="button" onClick={() => { search(""); filter(0); }}>{vi ? "Không có kết quả · Xóa bộ lọc" : "No results · Clear filters"}</button>}
    </Modal>
  </section>;
}
