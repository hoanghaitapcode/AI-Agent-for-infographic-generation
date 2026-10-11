import { useTranslations } from "next-intl";
import { LanguageSwitcher } from "@/components/LanguageSwitcher";
import { ThemeSwitcher } from "@/components/ThemeSwitcher";

import Link from "next/link";
import { ArrowLeft, ArrowUpRight, Check, Layers3, Sparkles } from "lucide-react";
import type { ReactNode } from "react";
import styles from "../auth.module.css";

export function AuthShell({ children }: { children: ReactNode }) {
  const t = useTranslations();
  return (
    <div className={styles.shell}>
      <header className={styles.header}>
        <Link href="/" className={styles.brand} aria-label={t("common.home")}>
          <span><Layers3 size={22} /></span>InfoCraft <small>VI</small>
        </Link>
        <div className={styles.headerActions}><LanguageSwitcher /><ThemeSwitcher /><Link href="/" className={styles.back}><ArrowLeft size={16} /><span>{t("common.backHome")}</span></Link></div>
      </header>
      <main className={styles.main}>
        <aside className={styles.story} aria-label={t("auth.workspace")}>
          <span className={styles.eyebrow}><Sparkles size={15} /> {t("auth.newPerspective")}</span>
          <h2>{t("landing.yourIdea")}<br />{t("auth.yourMark")}</h2>
          <p>{t("auth.storyDescription")}</p>
          <div className={styles.poster} aria-label={t("auth.posterLabel")}>
            <span className={styles.posterLabel}>{t("auth.dailyInspiration")}</span>
            <h3>{t("auth.greatThings")}<br />{t("auth.withIdea")}</h3>
            <div className={styles.posterSteps}>{[t("common.discover"), t("common.connect"), t("common.design")].map((text, i) => <div key={text}><span>0{i + 1}</span><strong>{text}</strong><ArrowUpRight size={17} /></div>)}</div>
            <div className={styles.posterFooter}>{t("auth.tellYourWay")} <Sparkles size={17} /></div>
          </div>
          <div className={styles.storyNotes}><span><Check size={15} /> {t("auth.vietnameseContent")}</span><span><Check size={15} /> {t("common.structured")}</span></div>
        </aside>
        <section className={styles.formColumn}>{children}</section>
      </main>
      <footer className={styles.footer}>{t("auth.footer")}</footer>
    </div>
  );
}
