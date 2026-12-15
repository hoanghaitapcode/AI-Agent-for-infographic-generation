"use client";

import { useEffect, type ReactNode } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useTranslations } from "next-intl";
import { ModalVisibilityContext } from "@/components/common/Modal";
import { Button } from "@/components/ui/button";
import { ROUTES } from "@/lib/constants/routes";
import { useEditorIdentity } from "../hooks/useEditorIdentity";

export function ProtectedWorkspace({ children, returnPath }: { children: ReactNode; returnPath: string }) {
  const t = useTranslations();
  const { replace } = useRouter();
  const { identity, ownerId, failed, retry } = useEditorIdentity();
  const verified = ownerId !== null && identity.userId === ownerId;
  const login = `${ROUTES.login}?next=${encodeURIComponent(returnPath)}`;

  useEffect(() => {
    if (identity.known && !identity.userId && !ownerId) replace(login);
  }, [identity.known, identity.userId, login, ownerId, replace]);

  return <>
    {!verified && <main className="app-theme space-y-3 p-6">
      <p role={failed || identity.known ? "alert" : "status"}>
        {t(failed ? "projects.checkError" : identity.known ? "generation.sessionExpired" : "projects.checking")}
      </p>
      {(failed || identity.known) && <Button variant="outline" onClick={retry}>{t("projects.retry")}</Button>}
      {identity.known && <Button asChild variant="ghost"><Link href={login} target={ownerId ? "_blank" : undefined}>{t("common.login")}</Link></Button>}
    </main>}
    {ownerId && <ModalVisibilityContext.Provider key={ownerId} value={verified}>
      <div className={verified ? "contents" : undefined} hidden={!verified}>{children}</div>
    </ModalVisibilityContext.Provider>}
  </>;
}
