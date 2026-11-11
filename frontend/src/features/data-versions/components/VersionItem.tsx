"use client";

import { useLocale, useTranslations } from "next-intl";
import type { VersionSummary } from "../types";
import { appTimeZone } from "@/i18n/config";

export interface VersionItemProps {
  version: VersionSummary;
  isLatest?: boolean;
  isSelected?: boolean;
  onPreview: (revision: number) => void;
  disabled?: boolean;
}

export function formatDate(isoString: string, locale = "vi"): string {
  try {
    const date = new Date(isoString);
    if (isNaN(date.getTime())) return isoString;
    return new Intl.DateTimeFormat(locale, {
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
      hour: "2-digit",
      minute: "2-digit",
      second: "2-digit",
      timeZone: appTimeZone,
    }).format(date);
  } catch {
    return isoString;
  }
}

export function VersionItem({
  version,
  isLatest = false,
  isSelected = false,
  onPreview,
  disabled = false,
}: VersionItemProps) {
  const t = useTranslations("versionHistory");
  const locale = useLocale();
  return (
    <div
      className={`flex items-center justify-between gap-2 p-3 rounded-lg border transition-all ${
        isSelected
          ? "border-primary bg-primary/10 shadow-sm"
          : "border-border bg-card hover:border-input hover:bg-accent/50"
      }`}
    >
      <div className="flex flex-col gap-1 min-w-0">
        <div className="flex flex-wrap items-center gap-2">
          <span className="font-semibold text-foreground text-sm">
            {t("item.revision", { n: version.revision })}
          </span>
          {isLatest && (
            <span className="px-2 py-0.5 text-xs font-medium rounded-full bg-primary/15 text-primary">
              {t("item.latest")}
            </span>
          )}
          {version.revision === 1 && (
            <span className="px-2 py-0.5 text-xs font-medium rounded-full bg-muted text-muted-foreground">
              {t("item.root")}
            </span>
          )}
        </div>
        <time
          dateTime={version.createdAt}
          className="text-xs text-muted-foreground truncate"
        >
          {formatDate(version.createdAt, locale)}
        </time>
      </div>

      <div className="flex items-center gap-2 shrink-0">
        <button
          type="button"
          disabled={disabled}
          onClick={() => onPreview(version.revision)}
          aria-label={t("item.previewAria", { n: version.revision })}
          className={`px-3 py-1.5 text-xs font-medium rounded-md transition-colors ${
            isSelected
              ? "bg-primary text-primary-foreground hover:opacity-90"
              : "bg-background border border-input text-foreground hover:bg-accent"
          } disabled:opacity-50 disabled:cursor-not-allowed`}
        >
          {isSelected ? t("item.viewing") : t("item.preview")}
        </button>
      </div>
    </div>
  );
}
