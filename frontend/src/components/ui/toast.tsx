"use client";

import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from "react";
import { useTranslations } from "next-intl";
import { CircleAlert, CircleCheck, X } from "lucide-react";
import { Button } from "./button";

type Notification = {
  id: string;
  kind: "success" | "error";
  title?: string;
  message: string;
  values?: Record<string, string | number>;
};
type Toast = Notification & { version: number; fingerprint: string };
type Notify = (notification: Notification | { id: string; kind: "dismiss" }) => void;

const ToastContext = createContext<Notify>(() => {});

export function useToast() {
  return useContext(ToastContext);
}

export function ToastProvider({ children }: { children: ReactNode }) {
  const t = useTranslations("notifications");
  const [toasts, setToasts] = useState<Toast[]>([]);
  const active = useRef<Toast[]>([]);
  const sequence = useRef(0);

  const dismiss = useCallback((id: string, version: number) => {
    active.current = active.current.filter(toast => toast.id !== id || toast.version !== version);
    setToasts(active.current);
  }, []);

  const notify = useCallback<Notify>(notification => {
    if (notification.kind === "dismiss") {
      const current = active.current.find(toast => toast.id === notification.id);
      if (current) dismiss(current.id, current.version);
      return;
    }
    const fingerprint = JSON.stringify([notification.kind, notification.title, notification.message, notification.values]);
    // Synchronous ref also catches repeated notifications in the same event.
    if (active.current.some(toast => toast.fingerprint === fingerprint)) return;
    const toast = { ...notification, fingerprint, version: ++sequence.current };
    active.current = [...active.current.filter(item => item.id !== toast.id), toast].slice(-3);
    setToasts(active.current);
  }, [dismiss]);

  return <ToastContext.Provider value={notify}>
    {children}
    <section aria-label={t("region")} className="pointer-events-none fixed inset-x-4 bottom-[max(1rem,env(safe-area-inset-bottom))] z-[100] flex flex-col gap-3 sm:left-auto sm:w-96">
      {toasts.map(toast => <ToastItem key={`${toast.id}:${toast.version}`} toast={toast} onDismiss={dismiss} />)}
    </section>
  </ToastContext.Provider>;
}

function ToastItem({ toast, onDismiss }: { toast: Toast; onDismiss: (id: string, version: number) => void }) {
  const t = useTranslations();
  const [paused, setPaused] = useState(false);
  useEffect(() => {
    if (paused) return;
    const timer = window.setTimeout(() => onDismiss(toast.id, toast.version), toast.kind === "error" ? 8000 : 4500);
    return () => window.clearTimeout(timer);
  }, [toast.id, toast.kind, toast.version, paused, onDismiss]);

  const Icon = toast.kind === "error" ? CircleAlert : CircleCheck;
  return <div role={toast.kind === "error" ? "alert" : "status"} aria-atomic="true"
    className="pointer-events-auto flex items-start gap-3 rounded-xl border border-border bg-popover p-3 text-popover-foreground shadow-lg"
    onMouseEnter={() => setPaused(true)} onMouseLeave={event => setPaused(event.currentTarget.contains(document.activeElement))}
    onFocus={() => setPaused(true)} onBlur={event => setPaused(event.currentTarget.matches(":hover") || event.currentTarget.contains(event.relatedTarget))}>
    <Icon aria-hidden="true" className={`mt-2 size-5 shrink-0 ${toast.kind === "error" ? "text-destructive" : "text-primary"}`} />
    <div className="min-w-0 flex-1 py-1">
      <p className="text-sm font-semibold">{t(toast.title ?? `notifications.${toast.kind}`)}</p>
      <p className="mt-1 break-words text-sm">{t(toast.message, toast.values)}</p>
    </div>
    <Button type="button" variant="ghost" size="icon" className="shrink-0" aria-label={t("notifications.dismiss")} onClick={() => onDismiss(toast.id, toast.version)}>
      <X aria-hidden="true" />
    </Button>
  </div>;
}
