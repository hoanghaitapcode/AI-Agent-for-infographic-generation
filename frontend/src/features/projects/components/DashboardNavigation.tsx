import Link from "next/link";
import { usePathname } from "next/navigation";
import { Settings2 } from "lucide-react";
import { useTranslations } from "next-intl";
import { Button } from "@/components/ui/button";
import { useHomeContext } from "@/components/layouts/HomeContext";
import { DASHBOARD_NAV } from "../constants";
import styles from "../dashboard.module.css";

export function DashboardNavigation({ onSettings, onNavigate }: { onSettings: () => void; onNavigate?: () => void }) {
  const t = useTranslations("projects.dashboard");
  const pathname = usePathname();
  const { guardNavigation } = useHomeContext();
  return <nav aria-label={t("navigation")} className={styles.navigation}>
    {DASHBOARD_NAV.map(({ key, href, icon: Icon }) => <Link key={key} href={href} aria-current={pathname === href || pathname.startsWith(`${href}/`) ? "page" : undefined}
      onClick={onNavigate} onNavigate={event => guardNavigation(event, href)}>
      <Icon size={19} strokeWidth={1.7} aria-hidden="true" />{t(`nav.${key}`)}
    </Link>)}
    <Button variant="ghost" onClick={() => { onNavigate?.(); onSettings(); }} className="h-auto min-h-11 justify-start px-3 py-3 font-normal"><Settings2 />{t("nav.settings")}</Button>
  </nav>;
}
