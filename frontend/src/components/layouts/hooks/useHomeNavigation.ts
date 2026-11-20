import { useCallback, useRef, useState } from "react";
import { usePathname, useRouter } from "next/navigation";
import { useToast } from "@/components/ui/toast";
import type { NavigationAttempt, NavigationState, PendingNavigation } from "@/types/navigation";

export function useHomeNavigation(signOut: () => Promise<void>) {
  const pathname = usePathname();
  const router = useRouter();
  const notify = useToast();
  const state = useRef<NavigationState>({ dirty: false, busy: false });
  const [pending, setPending] = useState<PendingNavigation | null>(null);
  const reportNavigationState = useCallback((next: NavigationState) => { state.current = next; }, []);
  function isBusy() {
    if (!state.current.busy) return false;
    notify({ id: "workspace-navigation", kind: "error", message: "projects.dashboard.waitForSave" });
    return true;
  }
  function guardNavigation(event: NavigationAttempt, href: string) {
    if (href === pathname) { event.preventDefault(); return; }
    if (isBusy()) { event.preventDefault(); return; }
    if (state.current.dirty) { event.preventDefault(); setPending({ kind: "route", href }); }
  }
  async function requestSignOut() {
    if (isBusy()) return;
    if (state.current.dirty) setPending({ kind: "logout" });
    else await signOut();
  }
  async function confirm() {
    if (!pending || isBusy()) return;
    setPending(null);
    if (pending.kind === "route") router.push(pending.href);
    else await signOut();
  }
  return { pending, cancel: () => setPending(null), confirm, guardNavigation, reportNavigationState, requestSignOut };
}
