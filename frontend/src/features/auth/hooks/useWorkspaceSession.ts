import { useEffect, useRef, useState, useSyncExternalStore } from "react";
import { usePathname, useRouter } from "next/navigation";
import { logout } from "@/features/auth/api";
import { sessionIdentity } from "@/features/auth/session-identity";
import { refreshSession } from "@/features/auth/session-refresh";
import { createTimedRequest } from "@/lib/api/request";
import { ROUTES } from "@/lib/constants/routes";
import { useToast } from "@/components/ui/toast";

export function useWorkspaceSession() {
  const identity = useSyncExternalStore(sessionIdentity.subscribe, sessionIdentity.getSnapshot, sessionIdentity.getServerSnapshot);
  const [loggingOut, setLoggingOut] = useState(false);
  const leaving = useRef(false);
  const mounted = useRef(false);
  const notify = useToast();
  const { replace } = useRouter();
  const pathname = usePathname() || ROUTES.projects;
  const destination = useRef(pathname);
  useEffect(() => { destination.current = pathname; }, [pathname]);
  useEffect(() => {
    mounted.current = true;
    return () => { mounted.current = false; };
  }, []);
  useEffect(() => { void refreshSession(); }, []);
  useEffect(() => {
    if (identity.known && !identity.userId && !loggingOut) {
      replace(`${ROUTES.login}?next=${encodeURIComponent(destination.current)}`);
    }
  }, [identity.known, identity.userId, loggingOut, replace]);

  async function signOut() {
    if (!mounted.current || leaving.current) return;
    leaving.current = true;
    setLoggingOut(true);
    const request = createTimedRequest();
    try {
      const confirmed = await logout(request.signal);
      if (!mounted.current) return;
      if (!confirmed) {
        sessionIdentity.invalidate();
        void refreshSession();
        leaving.current = false;
        setLoggingOut(false);
        return;
      }
      notify({ id: "auth", kind: "success", message: "notifications.loggedOut" }); replace(ROUTES.login);
    } catch {
      if (!mounted.current) return;
      notify({ id: "auth", kind: "error", message: "projects.logoutError" }); leaving.current = false; setLoggingOut(false);
    } finally { request.finish(); }
  }
  return {
    user: identity.user,
    loading: !identity.known && !identity.checkFailed,
    failed: identity.checkFailed,
    loggingOut,
    signOut,
    retry: refreshSession,
  };
}
