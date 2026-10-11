"use client";

import { useTranslations } from "next-intl";

import type { PersistenceState } from "../persistence";

export function SaveStatus({ state }: { state: PersistenceState }) {
  const t = useTranslations();
  let message: string;
  if (state.phase === "idle" || state.phase === "loading") message = t("editor.loading");
  else if (state.phase === "saving") message = t("editor.savingChanges");
  else if (state.error) message = state.error;
  else if (state.dirty) message = t("editor.dirty", { revision: state.savedRevision ?? 0 });
  else message = t("editor.saved", { revision: state.savedRevision ?? 0 });
  return <p role={state.error ? "alert" : "status"} aria-live="polite"
    className={`text-sm ${state.error ? "text-warning" : "text-muted-foreground"}`}>{message}</p>;
}
