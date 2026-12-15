import type { Metadata } from "next";
import { cookies } from "next/headers";
import { NextIntlClientProvider } from "next-intl";
import { getLocale, getTranslations } from "next-intl/server";
import { MockProvider } from "@/mocks/MockProvider";
import { ThemeProvider } from "@/components/ThemeSwitcher";
import { ToastProvider } from "@/components/ui/toast";
import { SessionSync } from "@/features/auth/components/SessionSync";
import "./globals.css";

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations("metadata");
  return { title: t("title"), description: t("description") };
}

export default async function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  const locale = await getLocale();
  const preference = (await cookies()).get("infocraft_theme")?.value;
  const theme = preference === "dark" ? "dark" : "light";
  return (
    <html lang={locale} data-theme={theme}>
      <body><NextIntlClientProvider><ToastProvider><ThemeProvider initialTheme={theme}><MockProvider><SessionSync />{children}</MockProvider></ThemeProvider></ToastProvider></NextIntlClientProvider></body>
    </html>
  );
}
