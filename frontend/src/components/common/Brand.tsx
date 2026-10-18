import Link from "next/link";
import type { ComponentProps } from "react";
import { Layers3 } from "lucide-react";
import { useTranslations } from "next-intl";
import { ROUTES } from "@/lib/constants/routes";

export function Brand({ href = ROUTES.home, onNavigate }: { href?: string; onNavigate?: ComponentProps<typeof Link>["onNavigate"] }) {
  const t = useTranslations("common");
  return <Link href={href} onNavigate={onNavigate} aria-label={t("home")} className="inline-flex shrink-0 items-center gap-2 text-xl font-bold tracking-tight focus-visible:rounded-lg focus-visible:outline-2 focus-visible:outline-ring">
    <span className="flex size-8 items-center justify-center rounded-lg bg-primary text-primary-foreground"><Layers3 size={19} aria-hidden="true" /></span>
    <span>InfoCraft</span>
  </Link>;
}
