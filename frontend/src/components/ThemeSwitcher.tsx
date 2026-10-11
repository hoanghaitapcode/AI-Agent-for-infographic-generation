"use client";

import { createContext, useContext, useState, useTransition, type ReactNode } from "react";
import { Moon, Sun } from "lucide-react";
import { useTranslations } from "next-intl";
import { setTheme } from "@/lib/theme-actions";
import { Button } from "@/components/ui/button";

export type Theme = "light" | "dark";

const ThemeContext = createContext<{
  theme: Theme;
  pending: boolean;
  failed: boolean;
  changeTheme: (theme: Theme) => void;
} | null>(null);

export function ThemeProvider({ initialTheme, children }: { initialTheme: Theme; children: ReactNode }) {
  const [theme, updateTheme] = useState(initialTheme);
  const [failed, setFailed] = useState(false);
  const [pending, startTransition] = useTransition();

  function changeTheme(next: Theme) {
    const previous = theme;
    updateTheme(next);
    document.documentElement.dataset.theme = next;
    setFailed(false);
    startTransition(async () => {
      try {
        await setTheme(next);
      } catch {
        updateTheme(previous);
        document.documentElement.dataset.theme = previous;
        setFailed(true);
      }
    });
  }

  return <ThemeContext.Provider value={{ theme, pending, failed, changeTheme }}>{children}</ThemeContext.Provider>;
}

export function ThemeSwitcher() {
  const context = useContext(ThemeContext);
  const t = useTranslations("common");
  if (!context) return null;
  const { theme, pending, failed, changeTheme } = context;
  const nextTheme = theme === "light" ? "dark" : "light";
  const Icon = nextTheme === "light" ? Sun : Moon;
  const label = t(nextTheme === "light" ? "themeSwitchToLight" : "themeSwitchToDark");

  return <div className="relative shrink-0">
    <Button type="button" variant="outline" size="icon" className="text-foreground"
      aria-label={label} title={label} disabled={pending}
      onClick={() => changeTheme(nextTheme)}>
      <Icon size={18} aria-hidden="true" />
    </Button>
    {failed && <span role="alert" className="absolute right-0 top-full z-50 w-52 rounded-md bg-popover p-2 text-xs text-destructive shadow">{t("themeError")}</span>}
  </div>;
}
