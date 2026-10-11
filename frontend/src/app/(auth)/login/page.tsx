import type { Metadata } from "next";
import { getTranslations } from "next-intl/server";
import { AuthShell } from "@/features/auth/components/AuthShell";
import { AuthForm } from "@/features/auth/components/AuthForm";
import { safeAuthDestination } from "@/features/auth/validation";

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations("metadata");
  return { title: t("login") };
}

export default async function LoginPage({ searchParams }: { searchParams: Promise<{ next?: string | string[] }> }) {
  const { next } = await searchParams;
  const destination = safeAuthDestination(typeof next === "string" ? next : undefined);
  return <AuthShell><AuthForm mode="login" destination={destination} /></AuthShell>;
}