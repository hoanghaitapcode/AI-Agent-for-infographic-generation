import { useState } from "react";
import Link from "next/link";
import { Menu } from "lucide-react";
import { useTranslations } from "next-intl";
import { Brand } from "@/components/common/Brand";
import { ActionLink } from "@/components/common/ActionLink";
import { LanguageSwitcher } from "@/components/LanguageSwitcher";
import { ThemeSwitcher } from "@/components/ThemeSwitcher";
import { Button } from "@/components/ui/button";
import { Sheet, SheetClose, SheetContent, SheetDescription, SheetTitle, SheetTrigger } from "@/components/ui/sheet";
import { ROUTES } from "@/lib/constants/routes";
import { LANDING_NAV } from "../constants";
import styles from "../landing.module.css";

export function LandingHeader() {
  const t = useTranslations();
  const [open, setOpen] = useState(false);
  return <header className={styles.header}><div className={styles.headerInner}>
    <Brand />
    <nav aria-label={t("landing.mainNav")} className={styles.desktopNav}>{LANDING_NAV.map(item => <a href={item.href} key={item.href}>{t(`common.${item.label}`)}</a>)}</nav>
    <div className={styles.headerActions}>
      <LanguageSwitcher /><ThemeSwitcher />
      <Button asChild variant="outline" className={styles.desktopLogin}><Link href={ROUTES.login}>{t("common.login")}</Link></Button>
      <ActionLink href={ROUTES.register} className={styles.headerCta}>{t("landing.redesign.start")}</ActionLink>
      <Sheet open={open} onOpenChange={setOpen}>
        <SheetTrigger asChild><Button variant="ghost" size="icon" className={styles.mobileMenu} aria-label={t("landing.openMenu")}><Menu /></Button></SheetTrigger>
        <SheetContent className="landing-theme">
          <SheetTitle className="pr-10 text-xl font-bold">InfoCraft</SheetTitle>
          <SheetDescription className="text-sm leading-6 text-muted-foreground">{t("landing.mobileDescription")}</SheetDescription>
          <nav aria-label={t("landing.mobileNav")} className="flex flex-col gap-2">
            {LANDING_NAV.map(item => <SheetClose asChild key={item.href}><a href={item.href} className="rounded-lg px-3 py-3 hover:bg-accent focus-visible:outline-2 focus-visible:outline-ring">{t(`common.${item.label}`)}</a></SheetClose>)}
            <SheetClose asChild><Button asChild variant="outline"><Link href={ROUTES.login}>{t("common.login")}</Link></Button></SheetClose>
          </nav>
          <ActionLink href={ROUTES.register}>{t("landing.redesign.start")}</ActionLink>
        </SheetContent>
      </Sheet>
    </div>
  </div></header>;
}
