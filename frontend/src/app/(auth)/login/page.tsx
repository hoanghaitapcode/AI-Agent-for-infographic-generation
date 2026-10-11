import type { Metadata } from "next";
import { AuthShell } from "@/features/auth/components/AuthShell";
import { AuthForm } from "@/features/auth/components/AuthForm";
import { safeAuthDestination } from "@/features/auth/validation";

export const metadata: Metadata = { title: "Đăng nhập | InfoCraft VI" };

export default async function LoginPage({ searchParams }: { searchParams: Promise<{ next?: string | string[] }> }) {
  const { next } = await searchParams;
  const destination = safeAuthDestination(typeof next === "string" ? next : undefined);
  return <AuthShell><AuthForm mode="login" destination={destination} /></AuthShell>;
}