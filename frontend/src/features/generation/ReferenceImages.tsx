import { useEffect, useRef, useState } from "react";
import { useTranslations } from "next-intl";
import styles from "./generation.module.css";

type Item = { file: File; url: string; regionNumber: number };

export function useReferences() {
  const [items, setItems] = useState<Item[]>([]);
  const [error, setError] = useState(false);
  const urls = useRef(new Set<string>());
  useEffect(() => {
    const active = urls.current;
    return () => { for (const url of active) URL.revokeObjectURL(url); };
  }, []);
  function add(files: File[]) {
    if (!files.length) return;
    if (items.length + files.length > 7 || files.some(file => !file.size || file.size > 8 * 1024 * 1024 ||
      !["image/png", "image/jpeg"].includes(file.type))) {
      setError(true);
      return;
    }
    setError(false);
    setItems([...items, ...files.map(file => {
      const url = URL.createObjectURL(file);
      urls.current.add(url);
      return { file, url, regionNumber: 0 };
    })]);
  }
  function remove(index?: number) {
    setError(false);
    const keep = items.filter((item, i) => {
      if (index !== undefined && index !== i) return true;
      URL.revokeObjectURL(item.url);
      urls.current.delete(item.url);
      return false;
    });
    setItems(keep);

  }
  function assign(index: number, regionNumber: number) {
    setItems(items.map((item, i) => {
      if (i === index) return { ...item, regionNumber };
      if (regionNumber && item.regionNumber === regionNumber) {
        return { ...item, regionNumber: items[index].regionNumber };
      }
      return item;
    }));
  }
  function unassign(index?: number) {
    setItems(current => current.map(item => {
      if (index === undefined || item.regionNumber === index + 1) return { ...item, regionNumber: 0 };
      return item.regionNumber > index + 1 ? { ...item, regionNumber: item.regionNumber - 1 } : item;
    }));
  }
  return { items, add, remove, assign, unassign, error };
}

export function ReferenceImages({ refs, count }: {
  refs: ReturnType<typeof useReferences>; count: number;
}) {
  const t = useTranslations("generation.imageEdit");
  const { items } = refs;
  return <div className={styles.references}>
    <label className={styles.inputLabel}>{t("addRefs")}
      <input type="file" multiple accept="image/png,image/jpeg" disabled={items.length >= 7}
        onChange={event => { refs.add(Array.from(event.target.files ?? [])); event.target.value = ""; }} />
    </label>
    {refs.error && <p role="alert" className={styles.error}>{t("refError")}</p>}
    {items.length > 0 && <>
      <strong>{t("referenceMode")}</strong>
      <p className={styles.fieldHelp}>{t("refHelp")}</p>
      {items.map(({ file, url, regionNumber }, i) => <div key={url + i} className={styles.referenceRow}>
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img alt="" width={42} height={42} src={url} />
        <span>{file.name}</span>
        <select aria-label={t("placement", { name: file.name })} value={regionNumber} disabled={!count}
          onChange={event => refs.assign(i, Number(event.target.value))}>
          <option value={0}>{t("chooseArea")}</option>
          {Array.from({ length: count }, (_, j) => <option value={j + 1} key={j}
            disabled={!regionNumber && items.some(item => item.regionNumber === j + 1)}>{t("area", { n: j + 1 })}</option>)}
        </select>
        <button type="button" aria-label={t("removeRef", { name: file.name })} onClick={() => refs.remove(i)}>×</button>
      </div>)}
      {count < items.length && <p role="status">{t("refMismatch", { images: items.length, areas: count })}</p>}
      <button type="button" className="justify-self-start underline" onClick={() => refs.remove()}>{t("clearRefs")}</button>
    </>}
  </div>;
}
