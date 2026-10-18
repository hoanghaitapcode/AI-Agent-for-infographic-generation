import { useEffect, useRef, useState } from "react";
import { usePathname, useRouter } from "next/navigation";
import { getMe, logout } from "@/features/auth/api";
import type { User } from "@/features/auth/types";
import { APIError } from "@/lib/api/client";
import { REQUEST_TIMEOUT_MS } from "@/lib/constants/generation";
import { ROUTES } from "@/lib/constants/routes";
import { useToast } from "@/components/ui/toast";

export function useWorkspaceSession() {
  const [user, setUser] = useState<User | null>(null);
  const [loading, setLoading] = useState(true);
  const [failed, setFailed] = useState(false);
  const [retry, setRetry] = useState(0);
  const [loggingOut, setLoggingOut] = useState(false);
  const leaving = useRef(false);
  const mounted = useRef(false);
  const notify = useToast();
  const router = useRouter();
  const pathname = usePathname() || ROUTES.projects;
  const [sessionRequest, setSessionRequest] = useState({ retry, router });
  if (sessionRequest.retry !== retry || sessionRequest.router !== router) {
    setSessionRequest({ retry, router });
    setLoading(true);
    setFailed(false);
  }
  const destination = useRef(pathname);
  useEffect(() => { destination.current = pathname; }, [pathname]);
  useEffect(() => {
    mounted.current = true;
    return () => { mounted.current = false; };
  }, []);
  useEffect(() => {
    let active = true;
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort("timeout"), REQUEST_TIMEOUT_MS);
    getMe(controller.signal).then(value => {
      if (!active || leaving.current) return;
      controller.signal.throwIfAborted();
      setUser(value); setLoading(false);
    }).catch(error => {
      if (!active || leaving.current) return;
      if (error instanceof APIError && error.status === 401) router.replace(`${ROUTES.login}?next=${encodeURIComponent(destination.current)}`);
      else { setFailed(true); setLoading(false); }
    }).finally(() => clearTimeout(timer));
    // Ignore obsolete session checks; each request keeps its own timeout.
    // Retrying a session check must not cancel an independent logout request.
    return () => { active = false; };
  }, [retry, router]);

  async function signOut() {
    if (!mounted.current || leaving.current) return;
    leaving.current = true;
    setLoggingOut(true);
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort("timeout"), REQUEST_TIMEOUT_MS);
    try {
      await logout(controller.signal); controller.signal.throwIfAborted();
      if (!mounted.current) return;
      notify({ id: "auth", kind: "success", message: "notifications.loggedOut" }); router.replace(ROUTES.login);
    } catch {
      if (!mounted.current) return;
      notify({ id: "auth", kind: "error", message: "projects.logoutError" }); leaving.current = false; setLoggingOut(false);
    } finally { clearTimeout(timer); }
  }
  return { user, loading, failed, loggingOut, signOut, retry: () => setRetry(value => value + 1) };
}
