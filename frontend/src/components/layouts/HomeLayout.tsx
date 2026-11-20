"use client";

import { useState, type ReactNode } from "react";
import { usePathname } from "next/navigation";
import { LoaderCircle } from "lucide-react";
import { MotionConfig } from "motion/react";
import { useTranslations } from "next-intl";
import { Brand } from "@/components/common/Brand";
import { AccountDialog } from "@/components/common/AccountDialog";
import { Modal } from "@/components/common/Modal";
import { Button } from "@/components/ui/button";
import { APP_THEME_CLASS } from "@/lib/constants/ui";
import { ROUTES } from "@/lib/constants/routes";
import { useWorkspaceSession } from "@/features/auth/hooks/useWorkspaceSession";
import { DashboardHeader } from "@/features/projects/components/DashboardHeader";
import { DashboardNavigation } from "@/features/projects/components/DashboardNavigation";
import { useHomeNavigation } from "./hooks/useHomeNavigation";
import { HomeContext } from "./HomeContext";
import styles from "@/features/projects/dashboard.module.css";

export function HomeLayout({ children }: { children: ReactNode }) {
  const t = useTranslations();
  const pathname = usePathname();
  const session = useWorkspaceSession();
  const navigation = useHomeNavigation(session.signOut);
  const [query, setQuery] = useState("");
  const [settingsOpen, setSettingsOpen] = useState(false);
  if (session.loading || !session.user) return <main className={`${APP_THEME_CLASS} flex min-h-screen flex-col items-center justify-center gap-4 bg-background px-5 text-foreground`}>
    <Brand />{session.failed ? <><p role="alert" className="max-w-md text-center text-sm text-destructive">{t("projects.checkError")}</p><Button onClick={session.retry}>{t("projects.retry")}</Button></>
      : <p role="status" className="flex items-center gap-2 text-sm text-muted-foreground"><LoaderCircle className="size-4 animate-spin motion-reduce:animate-none" />{t("projects.checking")}</p>}
  </main>;
  return <HomeContext.Provider value={{ query, setQuery, guardNavigation: navigation.guardNavigation, reportNavigationState: navigation.reportNavigationState }}>
    <MotionConfig reducedMotion="user"><div className={`${APP_THEME_CLASS} ${styles.shell}`}>
      <aside className={styles.sidebar}><div className={styles.sidebarBrand}><Brand href={ROUTES.projects} onNavigate={event => navigation.guardNavigation(event, ROUTES.projects)} /></div>
        <DashboardNavigation onSettings={() => setSettingsOpen(true)} />
        <div className={styles.sidebarNote}><p>{t("projects.dashboard.sidebarTitle")}</p><span>{t("projects.dashboard.sidebarDescription")}</span></div>
      </aside>
      <div className={styles.workspace}>
        <DashboardHeader user={session.user} query={query} onQueryChange={setQuery} onSettings={() => setSettingsOpen(true)} showSearch={pathname === ROUTES.projects}
          title={t(pathname === ROUTES.templates ? "projects.dashboard.nav.templates" : "projects.dashboard.nav.projects")} />
        {children}
      </div>
      <AccountDialog user={session.user} open={settingsOpen} onOpenChange={setSettingsOpen} loggingOut={session.loggingOut}
        onLogout={async () => { setSettingsOpen(false); await navigation.requestSignOut(); }} />
      <Modal open={Boolean(navigation.pending)} onOpenChange={open => { if (!open) navigation.cancel(); }} title={t("editor.leaveTitle")} description={t("editor.leaveNotice")}>
        <div className="mt-6 flex flex-wrap justify-end gap-3"><Button variant="outline" onClick={navigation.cancel}>{t("editor.stay")}</Button>
          <Button onClick={() => void navigation.confirm()}>{t("editor.leave")}</Button>
        </div>
      </Modal>
    </div></MotionConfig>
  </HomeContext.Provider>;
}
