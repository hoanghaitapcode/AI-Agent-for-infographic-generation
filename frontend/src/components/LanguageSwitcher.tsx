"use client";

import { useLocale, useTranslations } from "next-intl";
import { useTransition } from "react";
import { Languages } from "lucide-react";
import { setLocale } from "@/i18n/actions";
import { locales } from "@/i18n/config";
import { useToast } from "@/components/ui/toast";

export function LanguageSwitcher() {
  const locale = useLocale();
  const t = useTranslations("common");
  const [pending, startTransition] = useTransition();
  const notify = useToast();
  return <div className="relative shrink-0">
    <label className="inline-flex min-h-11 items-center gap-1 rounded-md border border-border px-1.5 text-xs text-foreground">
      <Languages size={13} aria-hidden="true" />
      <span className="sr-only">{t("language")}</span>
      <select aria-label={t("language")} value={locale} disabled={pending}
        className="max-w-16 cursor-pointer bg-background py-2 outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:cursor-wait"
        onChange={event => {
          const next = event.target.value;
          startTransition(async () => {
            try {
              await setLocale(next);
              notify({ id: "language", kind: "success", message: "notifications.languageChanged" });
            } catch {
              notify({ id: "language", kind: "error", message: "common.languageError" });
            }
          });
        }}>
        {locales.map(value => <option key={value} value={value} lang={value}>{value === "vi" ? "VI" : "EN"}</option>)}
      </select>
    </label>
  </div>;
}
