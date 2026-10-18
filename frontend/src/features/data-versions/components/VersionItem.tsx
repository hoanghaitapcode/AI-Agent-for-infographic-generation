"use client";

import type { VersionSummary } from "../types";
import { appTimeZone } from "@/i18n/config";

export interface VersionItemProps {
  version: VersionSummary;
  isLatest?: boolean;
  isSelected?: boolean;
  onPreview: (revision: number) => void;
  disabled?: boolean;
}

export function formatDate(isoString: string): string {
  try {
    const date = new Date(isoString);
    if (isNaN(date.getTime())) return isoString;
    return new Intl.DateTimeFormat("vi-VN", {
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
  return (
    <div
      className={`flex items-center justify-between p-3 rounded-lg border transition-all ${
        isSelected
          ? "border-emerald-500 bg-emerald-50/50 shadow-sm"
          : "border-slate-200 bg-white hover:border-slate-300 hover:bg-slate-50"
      }`}
    >
      <div className="flex flex-col gap-1 min-w-0">
        <div className="flex items-center gap-2">
          <span className="font-semibold text-slate-900 text-sm">
            Phiên bản r{version.revision}
          </span>
          {isLatest && (
            <span className="px-2 py-0.5 text-xs font-medium rounded-full bg-emerald-100 text-emerald-800">
              Mới nhất
            </span>
          )}
          {version.revision === 1 && (
            <span className="px-2 py-0.5 text-xs font-medium rounded-full bg-slate-100 text-slate-600">
              Gốc (r1)
            </span>
          )}
        </div>
        <time
          dateTime={version.createdAt}
          className="text-xs text-slate-500 truncate"
        >
          {formatDate(version.createdAt)}
        </time>
      </div>

      <div className="flex items-center gap-2 shrink-0">
        <button
          type="button"
          disabled={disabled}
          onClick={() => onPreview(version.revision)}
          aria-label={`Xem trước phiên bản r${version.revision}`}
          className={`px-3 py-1.5 text-xs font-medium rounded-md transition-colors ${
            isSelected
              ? "bg-emerald-600 text-white hover:bg-emerald-700"
              : "bg-white border border-slate-300 text-slate-700 hover:bg-slate-100"
          } disabled:opacity-50 disabled:cursor-not-allowed`}
        >
          {isSelected ? "Đang xem" : "Xem trước"}
        </button>
      </div>
    </div>
  );
}
