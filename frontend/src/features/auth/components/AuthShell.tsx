import { useTranslations } from "next-intl";
import { LanguageSwitcher } from "@/components/LanguageSwitcher";
import { ThemeSwitcher } from "@/components/ThemeSwitcher";

import Link from "next/link";
import { ArrowLeft } from "lucide-react";
import { Brand } from "@/components/common/Brand";
import type { ReactNode } from "react";
import styles from "../auth.module.css";

export function AuthShell({ children }: { children: ReactNode }) {
  const t = useTranslations();
  return (
    <div className={styles.shell}>
      <header className={styles.header}>
        <Brand />
        <div className={styles.headerActions}><LanguageSwitcher /><ThemeSwitcher /><Link href="/" className={styles.back}><ArrowLeft size={16} aria-hidden="true" /><span>{t("common.backHome")}</span></Link></div>
      </header>
      <main className={styles.main}>{children}</main>
    </div>
  );
}
