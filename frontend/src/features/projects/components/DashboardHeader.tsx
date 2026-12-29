import { useState } from "react";
import { ChevronDown, Menu, Search } from "lucide-react";
import { useTranslations } from "next-intl";
import type { User } from "@/features/auth/types";
import { Brand } from "@/components/common/Brand";
import { LanguageSwitcher } from "@/components/LanguageSwitcher";
import { ThemeSwitcher } from "@/components/ThemeSwitcher";
import { WalletButton } from "@/features/billing/WalletButton";
import { Button } from "@/components/ui/button";
import { Sheet, SheetContent, SheetDescription, SheetTitle, SheetTrigger } from "@/components/ui/sheet";
import { APP_THEME_CLASS } from "@/lib/constants/ui";
import { ROUTES } from "@/lib/constants/routes";
import { useHomeContext } from "@/components/layouts/HomeContext";
import { DashboardNavigation } from "./DashboardNavigation";
import { PROJECT_NAME_MAX_LENGTH } from "../constants";
import styles from "../dashboard.module.css";

export function DashboardHeader({ user, query, onQueryChange, onSettings, showSearch = true, title }: {
  user: User; query: string; onQueryChange: (query: string) => void; onSettings: () => void; showSearch?: boolean; title?: string;
}) {
  const t = useTranslations("projects.dashboard");
  const [open, setOpen] = useState(false);
  const { guardNavigation } = useHomeContext();
  const name = user.displayName || user.email;
  return <header className={styles.header}>
    <div className={styles.mobileBrand}>
      <Sheet open={open} onOpenChange={setOpen}>
        <SheetTrigger asChild><Button variant="ghost" size="icon" aria-label={t("openNavigation")}><Menu /></Button></SheetTrigger>
        <SheetContent className={APP_THEME_CLASS}>
          <SheetTitle className="pr-10 text-xl font-bold">InfoCraft</SheetTitle><SheetDescription className="text-sm text-muted-foreground">{t("navigationDescription")}</SheetDescription>
          <DashboardNavigation onNavigate={() => setOpen(false)} onSettings={onSettings} />
        </SheetContent>
      </Sheet>
      <Brand href={ROUTES.projects} onNavigate={event => guardNavigation(event, ROUTES.projects)} />
    </div>
    {showSearch ? <label className={styles.search}><Search size={18} aria-hidden="true" /><span className="sr-only">{t("search")}</span>
      <input type="search" value={query} maxLength={PROJECT_NAME_MAX_LENGTH} onChange={event => onQueryChange(event.target.value)} placeholder={t("searchPlaceholder")} />
    </label> : <p className={styles.headerTitle}>{title}</p>}
    <div className={styles.headerActions}><WalletButton /><div className={styles.preferences}><LanguageSwitcher /><ThemeSwitcher /></div>
      <Button variant="ghost" className={styles.accountButton} onClick={onSettings} aria-label={t("openAccount")} aria-haspopup="dialog">
        <span className={styles.avatar}>{Array.from(name.trim())[0]?.toLocaleUpperCase() || "?"}</span><span className={styles.accountName}>{name}</span><ChevronDown className={styles.accountChevron} />
      </Button>
    </div>
  </header>;
}
