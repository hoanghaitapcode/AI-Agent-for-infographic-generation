"use client";

import { useRef, useState } from "react";
import { LoaderCircle } from "lucide-react";
import { Modal } from "./Modal";
import { Button } from "@/components/ui/button";

export function ConfirmDialog({ open, onOpenChange, title, description, confirmLabel, cancelLabel, pendingLabel, errorMessage, onConfirm }: {
  open: boolean; onOpenChange: (open: boolean) => void; title: string; description: string; confirmLabel: string; cancelLabel: string;
  pendingLabel: string; errorMessage: string; onConfirm: () => Promise<void>;
}) {
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  const running = useRef(false);
  async function confirm() {
    if (running.current) return;
    running.current = true;
    setBusy(true);
    setFailed(false);
    try { await onConfirm(); onOpenChange(false); }
    catch { setFailed(true); }
    finally { running.current = false; setBusy(false); }
  }
  return <Modal open={open} onOpenChange={next => { setFailed(false); onOpenChange(next); }} title={title} description={description} busy={busy}>
    {failed && <p role="alert" className="mt-4 text-sm text-destructive">{errorMessage}</p>}
    <div className="mt-6 flex flex-wrap justify-end gap-3">
      <Button variant="outline" disabled={busy} onClick={() => onOpenChange(false)}>{cancelLabel}</Button>
      <Button disabled={busy} onClick={() => void confirm()} className="bg-destructive text-white hover:bg-destructive/90">
        {busy && <LoaderCircle className="animate-spin motion-reduce:animate-none" />}{busy ? pendingLabel : confirmLabel}
      </Button>
    </div>
  </Modal>;
}
