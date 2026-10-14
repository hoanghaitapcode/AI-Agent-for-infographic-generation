"use client";

import { createContext, useContext, useState, useTransition, type ReactNode } from "react";
import { Moon, Sun } from "lucide-react";
import { useTranslations } from "next-intl";
import { setTheme } from "@/lib/theme-actions";
import { Button } from "@/components/ui/button";
import { useToast } from "@/components/ui/toast";

export type Theme = "light" | "dark";

const ThemeContext = createContext<{
  theme: Theme;
  pending: boolean;
  changeTheme: (theme: Theme) => void;
} | null>(null);

export function ThemeProvider({ initialTheme, children }: { initialTheme: Theme; children: ReactNode }) {
  const [theme, updateTheme] = useState(initialTheme);
  const [pending, startTransition] = useTransition();
  const notify = useToast();

  function changeTheme(next: Theme) {
    const previous = theme;
    updateTheme(next);
    document.documentElement.dataset.theme = next;
    startTransition(async () => {
      try {
        await setTheme(next);
        notify({ id: "theme", kind: "success", message: next === "dark" ? "notifications.darkEnabled" : "notifications.lightEnabled" });
      } catch {
        updateTheme(previous);
        document.documentElement.dataset.theme = previous;
        notify({ id: "theme", kind: "error", message: "common.themeError" });
      }
    });
  }

  return <ThemeContext.Provider value={{ theme, pending, changeTheme }}>{children}</ThemeContext.Provider>;
}

export function ThemeSwitcher() {
  const context = useContext(ThemeContext);
  const t = useTranslations("common");
  if (!context) return null;
  const { theme, pending, changeTheme } = context;
  const nextTheme = theme === "light" ? "dark" : "light";
  const Icon = nextTheme === "light" ? Sun : Moon;
  const label = t(nextTheme === "light" ? "themeSwitchToLight" : "themeSwitchToDark");

  return <div className="relative shrink-0">
    <Button type="button" variant="outline" size="icon" className="text-foreground"
      aria-label={label} title={label} disabled={pending}
      onClick={() => changeTheme(nextTheme)}>
      <Icon size={18} aria-hidden="true" />
    </Button>
  </div>;
}
