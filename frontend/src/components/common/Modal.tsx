"use client";

import * as Dialog from "@radix-ui/react-dialog";
import { X } from "lucide-react";
import { useTranslations } from "next-intl";
import { useRef, type ReactNode, type RefObject } from "react";
import { Button } from "@/components/ui/button";
import { APP_THEME_CLASS } from "@/lib/constants/ui";

export function Modal({ open, onOpenChange, title, description, children, busy = false, returnFocusRef }: {
  open: boolean; onOpenChange: (open: boolean) => void; title: string; description: string; children: ReactNode; busy?: boolean;
  returnFocusRef?: RefObject<HTMLElement | null>;
}) {
  const t = useTranslations("common");
  const returnFocus = useRef<HTMLElement | null>(null);
  return <Dialog.Root open={open} onOpenChange={next => { if (!busy) onOpenChange(next); }}>
    <Dialog.Portal>
      <Dialog.Overlay className="fixed inset-0 z-50 bg-black/50 data-[state=open]:animate-in data-[state=open]:fade-in-0 motion-reduce:animate-none" />
      <Dialog.Content onOpenAutoFocus={() => { returnFocus.current = document.activeElement instanceof HTMLElement ? document.activeElement : null; }}
        onCloseAutoFocus={event => {
          event.preventDefault();
          const previous = returnFocusRef?.current ?? returnFocus.current;
          const target = previous?.getClientRects().length ? previous : previous?.closest("details")?.querySelector("summary");
          if (target instanceof HTMLElement && target.isConnected) target.focus();
        }}
        className={`${APP_THEME_CLASS} fixed left-1/2 top-1/2 z-50 max-h-[85dvh] w-[calc(100%_-_2rem)] max-w-md -translate-x-1/2 -translate-y-1/2 overflow-y-auto rounded-2xl border border-border bg-popover p-5 text-popover-foreground shadow-xl sm:p-6`}>
        <Dialog.Title className="pr-10 text-lg font-semibold">{title}</Dialog.Title>
        <Dialog.Description className="mt-2 break-words pr-4 text-sm leading-6 text-muted-foreground">{description}</Dialog.Description>
        {children}
        <Dialog.Close asChild><Button variant="ghost" size="icon" disabled={busy} aria-label={t("closeDialog")} className="absolute right-2 top-2"><X /></Button></Dialog.Close>
      </Dialog.Content>
    </Dialog.Portal>
  </Dialog.Root>;
}
