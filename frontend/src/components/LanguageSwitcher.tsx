"use client";

import { useLocale, useTranslations } from "next-intl";
import { useState, useTransition } from "react";
import { Languages } from "lucide-react";
import { setLocale } from "@/i18n/actions";
import { locales } from "@/i18n/config";

export function LanguageSwitcher() {
  const locale = useLocale();
  const t = useTranslations("common");
  const [pending, startTransition] = useTransition();
  const [failed, setFailed] = useState(false);
  return <div className="relative shrink-0">
    <label className="inline-flex min-h-11 items-center gap-1 rounded-md border border-border px-1.5 text-xs text-foreground">
      <Languages size={13} aria-hidden="true" />
      <span className="sr-only">{t("language")}</span>
      <select aria-label={t("language")} value={locale} disabled={pending}
        className="max-w-16 cursor-pointer bg-background py-2 outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:cursor-wait"
        onChange={event => {
          const next = event.target.value;
          setFailed(false);
          startTransition(async () => {
            try { await setLocale(next); } catch { setFailed(true); }
          });
        }}>
        {locales.map(value => <option key={value} value={value} lang={value}>{value === "vi" ? "VI" : "EN"}</option>)}
      </select>
    </label>
    {failed && <span role="alert" className="absolute right-0 top-full z-50 w-52 rounded-md bg-background p-2 text-xs text-destructive shadow">{t("languageError")}</span>}
  </div>;
}
