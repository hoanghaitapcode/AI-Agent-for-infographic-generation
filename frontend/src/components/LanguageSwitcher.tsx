"use client";

import { useLocale, useTranslations } from "next-intl";
import { useTransition } from "react";
import { setLocale } from "@/i18n/actions";
import { type Locale, locales } from "@/i18n/config";
import { useToast } from "@/components/ui/toast";

function VietnamFlag() {
  return <svg viewBox="0 0 30 20" aria-hidden="true" className="h-4 w-6 overflow-hidden rounded-[3px] shadow-sm">
    <rect width="30" height="20" fill="#da251d" />
    <path d="m15 3.1 1.52 4.67h4.91l-3.97 2.89 1.52 4.67L15 12.44l-3.98 2.89 1.52-4.67-3.97-2.89h4.91L15 3.1Z" fill="#ff0" />
  </svg>;
}

function UnitedStatesFlag() {
  return <svg viewBox="0 0 30 20" aria-hidden="true" className="h-4 w-6 overflow-hidden rounded-[3px] shadow-sm">
    <rect width="30" height="20" fill="#fff" />
    <path fill="#b22234" d="M0 0h30v1.54H0zm0 3.08h30v1.54H0zm0 3.08h30V8.2H0zm0 3.08h30v1.54H0zm0 3.08h30v1.54H0zm0 3.08h30v1.54H0zm0 3.08h30V20H0z" />
    <path fill="#3c3b6e" d="M0 0h13.1v10.77H0z" />
    <path fill="#fff" d="m2 1.2.28.72h.77l-.62.45.24.73L2 2.65l-.62.45.24-.73L1 1.92h.77zm3.2 0 .28.72h.77l-.62.45.24.73-.67-.45-.62.45.24-.73-.62-.45h.77zm3.2 0 .28.72h.77l-.62.45.24.73-.67-.45-.62.45.24-.73-.62-.45h.77zm3.2 0 .28.72h.77l-.62.45.24.73-.67-.45-.62.45.24-.73-.62-.45h.77zM3.6 3.3l.28.72h.77l-.62.45.24.73-.67-.45-.62.45.24-.73-.62-.45h.77zm3.2 0 .28.72h.77l-.62.45.24.73-.67-.45-.62.45.24-.73-.62-.45h.77zm3.2 0 .28.72h.77l-.62.45.24.73-.67-.45-.62.45.24-.73-.62-.45h.77zM2 5.4l.28.72h.77l-.62.45.24.73L2 6.85l-.62.45.24-.73L1 6.12h.77zm3.2 0 .28.72h.77l-.62.45.24.73-.67-.45-.62.45.24-.73-.62-.45h.77zm3.2 0 .28.72h.77l-.62.45.24.73-.67-.45-.62.45.24-.73-.62-.45h.77zm3.2 0 .28.72h.77l-.62.45.24.73-.67-.45-.62.45.24-.73-.62-.45h.77zM3.6 7.5l.28.72h.77l-.62.45.24.73-.67-.45-.62.45.24-.73-.62-.45h.77zm3.2 0 .28.72h.77l-.62.45.24.73-.67-.45-.62.45.24-.73-.62-.45h.77zm3.2 0 .28.72h.77l-.62.45.24.73-.67-.45-.62.45.24-.73-.62-.45h.77z" />
  </svg>;
}

export function LanguageSwitcher() {
  const locale = useLocale();
  const t = useTranslations("common");
  const [pending, startTransition] = useTransition();
  const notify = useToast();

  function changeLocale(next: Locale) {
    if (next === locale || pending) return;
    startTransition(async () => {
      try {
        await setLocale(next);
        notify({ id: "language", kind: "success", message: "notifications.languageChanged" });
      } catch {
        notify({ id: "language", kind: "error", message: "common.languageError" });
      }
    });
  }

  return <div role="group" aria-label={t("language")} className="inline-flex min-h-11 shrink-0 items-center gap-1 rounded-md border border-border px-1.5">
    {locales.map(value => {
      const selected = locale === value;
      return <button key={value} type="button" lang={value} aria-label={value === "vi" ? "Tiếng Việt" : "English"}
        aria-pressed={selected} disabled={pending} onClick={() => changeLocale(value)}
        className={`flex size-8 items-center justify-center rounded-md border transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:cursor-wait ${selected ? "border-primary bg-primary/10" : "border-transparent hover:bg-muted"}`}>
        {value === "vi" ? <VietnamFlag /> : <UnitedStatesFlag />}
      </button>;
    })}
  </div>;
}
