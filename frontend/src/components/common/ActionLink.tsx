import Link from "next/link";
import { ArrowUpRight } from "lucide-react";
import type { ComponentProps, ReactNode } from "react";
import { Button } from "@/components/ui/button";

export function ActionLink({ href, children, variant = "default", className }: {
  href: string; children: ReactNode; variant?: ComponentProps<typeof Button>["variant"]; className?: string;
}) {
  return <Button asChild variant={variant} className={className}><Link href={href}>{children}<ArrowUpRight aria-hidden="true" /></Link></Button>;
}
