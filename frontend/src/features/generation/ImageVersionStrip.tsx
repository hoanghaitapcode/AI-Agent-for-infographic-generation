"use client";

import { useEffect, useRef } from "react";
import { useTranslations } from "next-intl";
import { Check } from "lucide-react";
import { Button } from "@/components/ui/button";
import type { useImageVersions } from "./useImageVersions";
import styles from "./generation.module.css";

export function ImageVersionStrip({ history, pending, onSelect }: { history: ReturnType<typeof useImageVersions>; pending: boolean; onSelect?: () => void }) {
  const t = useTranslations("generation.imageHistory");
  const list = useRef<HTMLUListElement>(null);
  const versionId = history.selected?.versionId;

  useEffect(() => {
    const strip = list.current;
    const selected = strip?.querySelector<HTMLButtonElement>('[aria-pressed="true"]');
    if (!strip || !selected) return;
    const bounds = strip.getBoundingClientRect();
    const item = selected.getBoundingClientRect();
    if (item.right > bounds.right) strip.scrollLeft += item.right - bounds.right + 8;
    if (item.left < bounds.left) strip.scrollLeft -= bounds.left - item.left + 8;
  }, [versionId]);

  if (!history.items.length && !history.loading && !history.error) return null;
  return <section className={styles.imageHistory} aria-label={t("title")} aria-busy={history.loading}>
    <div className={styles.historyHeader}>
      <div><h3>{t("title")}</h3>
        {history.selected && <p className={styles.historySelection}>
          {t("viewing", { number: history.selected.versionNumber })} · {t(history.selected.operation === "edit" ? "edited" : "generated")}
        </p>}
      </div>
      {history.hasOlder && <Button size="sm" variant="ghost" disabled={history.loading} onClick={() => void history.loadOlder()}>{t("older")}</Button>}
    </div>
    {history.loading && !history.items.length && <p role="status">{t("loading")}</p>}
    {history.error && <div className={styles.historyHeader}>
      <p role="alert">{t("loadFailed")}</p>
      {history.error === "latest" && <Button size="sm" variant="outline" onClick={history.retry}>{t("retry")}</Button>}
    </div>}
    <ul className={styles.versionStrip} ref={list} onKeyDown={event => {
      if (event.key !== "ArrowLeft" && event.key !== "ArrowRight" && event.key !== "Home" && event.key !== "End") return;
      const buttons = Array.from(event.currentTarget.querySelectorAll("button"));
      const index = buttons.findIndex(button => button === event.target);
      if (index < 0) return;
      const next = event.key === "Home" ? 0 : event.key === "End" ? buttons.length - 1 : index + (event.key === "ArrowRight" ? 1 : -1);
      event.preventDefault();
      buttons[next]?.focus();
    }}>
      {history.items.map(item => <li key={item.versionId}>
        <button type="button" aria-pressed={item.versionId === versionId} aria-label={t("version", { number: item.versionNumber })} onClick={() => {
          onSelect?.();
          history.select(item.versionId, pending);
        }}>
          {/* The same authenticated asset URL serves the preview and the native lazy thumbnail. */}
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img src={item.assetUrl} alt="" loading="lazy" decoding="async" width={68} height={52} />
          <span>{item.versionId === versionId && <Check size={13} aria-hidden="true" />}V{item.versionNumber}</span>
        </button>
      </li>)}
    </ul>
  </section>;
}
