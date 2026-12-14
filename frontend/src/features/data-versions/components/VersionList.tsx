"use client";

import { useTranslations } from "next-intl";
import type { VersionSummary } from "../types";
import { VersionItem } from "./VersionItem";

export interface VersionListProps {
  versions: VersionSummary[];
  loading?: boolean;
  loadingMore?: boolean;
  hasMore?: boolean;
  /** Already-localized error text (mapped from a stable error code upstream). */
  error?: string | null;
  selectedRevision?: number | null;
  onPreview: (revision: number) => void;
  onLoadMore: () => void;
  onRefresh: () => void;
}

export function VersionList({
  versions,
  loading = false,
  loadingMore = false,
  hasMore = false,
  error = null,
  selectedRevision = null,
  onPreview,
  onLoadMore,
  onRefresh,
}: VersionListProps) {
  const t = useTranslations("versionHistory");
  const latestRevision = versions.length > 0 ? versions[0].revision : null;

  return (
    <div className="flex flex-col h-full space-y-4">
      {/* Header with Title and Refresh */}
      <div className="flex items-center justify-between pb-2 border-b border-border">
        <div className="min-w-0">
          <h3 className="font-semibold text-foreground text-sm">
            {t("list.title")}
          </h3>
          <p className="text-xs text-muted-foreground break-words">
            {versions.length > 0
              ? t("list.count", { count: versions.length })
              : t("list.subtitle")}
          </p>
        </div>
        <button
          type="button"
          disabled={loading || loadingMore}
          onClick={onRefresh}
          aria-label={t("list.refreshAria")}
          className="flex shrink-0 items-center gap-1.5 px-2.5 py-1.5 text-xs font-medium rounded-md border border-input bg-background text-foreground hover:bg-accent transition-colors disabled:opacity-50"
        >
          <svg
            className={`w-3.5 h-3.5 ${loading ? "animate-spin motion-reduce:animate-none" : ""}`}
            fill="none"
            stroke="currentColor"
            viewBox="0 0 24 24"
          >
            <path
              strokeLinecap="round"
              strokeLinejoin="round"
              strokeWidth={2}
              d="M4 4v5h.582m15.356 2A8.001 8.001 0 004.582 9m0 0H9m11 11v-5h-.581m0 0a8.003 8.003 0 01-15.357-2m15.357 2H15"
            />
          </svg>
          {t("list.refresh")}
        </button>
      </div>

      {/* Error state banner */}
      {error && (
        <div
          role="alert"
          className="p-3 rounded-lg border border-destructive/40 bg-destructive/10 text-xs text-destructive space-y-2"
        >
          <div className="flex items-start justify-between">
            <div className="min-w-0">
              <p className="font-semibold">{t("list.errorLabel")}</p>
              <p className="mt-0.5 break-words">{error}</p>
            </div>
            <button
              type="button"
              onClick={onRefresh}
              className="text-xs underline font-medium shrink-0 ml-2 hover:opacity-80"
            >
              {t("list.retry")}
            </button>
          </div>
        </div>
      )}

      {/* Loading initial list */}
      {loading && versions.length === 0 && (
        <div className="py-8 flex flex-col items-center justify-center text-muted-foreground">
          <div className="h-6 w-6 animate-spin rounded-full border-2 border-primary border-t-transparent motion-reduce:animate-none" />
          <span className="text-xs mt-2">{t("list.loading")}</span>
        </div>
      )}

      {/* Empty state */}
      {!loading && !error && versions.length === 0 && (
        <div className="py-8 text-center border border-dashed rounded-lg border-border p-4">
          <p className="text-xs text-muted-foreground break-words">
            {t("list.empty")}
          </p>
          <p className="text-[11px] text-muted-foreground/80 mt-1 break-words">
            {t("list.emptyHelp")}
          </p>
        </div>
      )}

      {/* Versions list */}
      {versions.length > 0 && (
        <div className="flex-1">
          {versions.map((v) => (
            <VersionItem
              key={v.revision}
              version={v}
              isLatest={v.revision === latestRevision}
              isSelected={v.revision === selectedRevision}
              onPreview={onPreview}
              disabled={loading || loadingMore}
            />
          ))}

          {/* Load more button */}
          {hasMore && (
            <div className="pt-2 text-center">
              <button
                type="button"
                disabled={loadingMore}
                onClick={onLoadMore}
                className="w-full py-2 px-3 text-xs font-medium text-foreground bg-muted hover:bg-accent rounded-lg transition-colors disabled:opacity-50 flex items-center justify-center gap-1.5"
              >
                {loadingMore ? (
                  <>
                    <div className="h-3.5 w-3.5 animate-spin rounded-full border-2 border-foreground border-t-transparent motion-reduce:animate-none" />
                    {t("list.loadingMore")}
                  </>
                ) : (
                  t("list.loadMore")
                )}
              </button>
            </div>
          )}
        </div>
      )}
    </div>
  );
}
