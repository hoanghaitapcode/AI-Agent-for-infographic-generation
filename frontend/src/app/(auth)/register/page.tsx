import type { Metadata } from "next";
import { AuthShell } from "@/features/auth/components/AuthShell";
import { AuthForm } from "@/features/auth/components/AuthForm";
import { safeAuthDestination } from "@/features/auth/validation";

export const metadata: Metadata = { title: "Đăng ký | InfoCraft VI" };

export default async function RegisterPage({ searchParams }: { searchParams: Promise<{ next?: string | string[] }> }) {
  const { next } = await searchParams;
  const destination = safeAuthDestination(typeof next === "string" ? next : undefined);
  return <AuthShell><AuthForm mode="register" destination={destination} /></AuthShell>;
}