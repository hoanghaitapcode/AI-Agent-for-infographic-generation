"use client";

import { useTranslations } from "next-intl";

type Props = { canSave: boolean; saving: boolean; onSave: () => Promise<boolean> };

export function SaveDocumentButton({ canSave, saving, onSave }: Props) {
  const t = useTranslations();
  return <button type="button" disabled={!canSave} onClick={() => { void onSave(); }}
    className="rounded-lg bg-emerald-800 px-4 py-2 text-sm font-semibold text-white hover:bg-emerald-900 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-emerald-800 disabled:cursor-not-allowed disabled:opacity-50">
    {saving ? t("editor.saving") : t("editor.save")}
  </button>;
}
