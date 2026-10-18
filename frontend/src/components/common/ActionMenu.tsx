"use client";

import { useEffect, useRef, type ReactNode } from "react";
import { MoreHorizontal } from "lucide-react";
import { Button } from "@/components/ui/button";

export function ActionMenu({ label, children }: { label: string; children: ReactNode }) {
  const ref = useRef<HTMLDetailsElement>(null);
  useEffect(() => {
    function outside(event: PointerEvent) { if (event.target instanceof Node && !ref.current?.contains(event.target) && ref.current) ref.current.open = false; }
    function escape(event: KeyboardEvent) {
      if (event.key === "Escape" && ref.current?.open) { ref.current.open = false; ref.current.querySelector("summary")?.focus(); }
    }
    document.addEventListener("pointerdown", outside);
    document.addEventListener("keydown", escape);
    return () => { document.removeEventListener("pointerdown", outside); document.removeEventListener("keydown", escape); };
  }, []);
  return <details ref={ref} className="relative">
    <Button asChild variant="ghost" size="icon" className="size-9 list-none bg-card/95 [&::-webkit-details-marker]:hidden"><summary aria-label={label}><MoreHorizontal /></summary></Button>
    <div className="absolute right-0 top-11 z-20 flex w-48 flex-col gap-1 rounded-xl border border-border bg-popover p-1.5 text-popover-foreground shadow-lg"
      onClick={event => { if ((event.target as Element).closest("a,button") && ref.current) ref.current.open = false; }}>
      {children}
    </div>
  </details>;
}
