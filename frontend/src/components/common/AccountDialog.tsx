"use client";

import { LogOut } from "lucide-react";
import { useTranslations } from "next-intl";
import type { User } from "@/features/auth/types";
import { Modal } from "./Modal";
import { LanguageSwitcher } from "@/components/LanguageSwitcher";
import { ThemeSwitcher } from "@/components/ThemeSwitcher";
import { Button } from "@/components/ui/button";

export function AccountDialog({ user, open, onOpenChange, loggingOut, onLogout }: { user: User; open: boolean; onOpenChange: (open: boolean) => void; loggingOut: boolean; onLogout: () => Promise<void> }) {
  const t = useTranslations("projects.dashboard.account");
  return <Modal open={open} onOpenChange={onOpenChange} title={t("title")} description={t("description")} busy={loggingOut}>
    <div className="mt-5 space-y-5">
      <div className="rounded-xl border border-border bg-muted/40 p-4"><p className="break-words font-semibold">{user.displayName || user.email}</p><p className="mt-1 break-all text-sm text-muted-foreground">{user.email}</p></div>
      <div className="flex flex-wrap items-center justify-between gap-3"><span className="text-sm">{t("language")}</span><LanguageSwitcher /></div>
      <div className="flex flex-wrap items-center justify-between gap-3"><span className="text-sm">{t("theme")}</span><ThemeSwitcher /></div>
      <Button variant="outline" disabled={loggingOut} onClick={() => void onLogout()} className="w-full text-destructive"><LogOut />{loggingOut ? t("loggingOut") : t("logout")}</Button>
    </div>
  </Modal>;
}
