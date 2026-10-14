"use client";

import { useTranslations } from "next-intl";
import { LanguageSwitcher } from "@/components/LanguageSwitcher";
import { ThemeSwitcher } from "@/components/ThemeSwitcher";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { getMe, logout, type User } from "@/features/auth";
import { ProjectList } from "@/features/projects";
import { APIError } from "@/lib/api/client";
import { useToast } from "@/components/ui/toast";

export default function ProjectsPage() {
  const t = useTranslations();
  const [user, setUser] = useState<User | null>(null);
  const [isLoading, setIsLoading] = useState(true);
  const [authError, setAuthError] = useState(false);
  const [attempt, setAttempt] = useState(0);
  const router = useRouter();
  const notify = useToast();
  const loggingOut = useRef(false);
  const [logoutPending, setLogoutPending] = useState(false);

  // Chạy 1 lần duy nhất ngay khi mở trang Projects
  useEffect(() => {
    const controller = new AbortController();
    getMe(controller.signal)
      .then((currentUser) => {
        if (controller.signal.aborted) return;
        setUser(currentUser);
        setIsLoading(false);
      })
      .catch((err) => {
        if (controller.signal.aborted) return;
        if (err instanceof APIError && err.status === 401) router.replace("/login");
        else {
          setAuthError(true);
          setIsLoading(false);
        }
      });
    return () => controller.abort();
  }, [router, attempt]);

  // Xử lý nút Đăng xuất
  const handleLogout = async () => {
    if (loggingOut.current) return;
    loggingOut.current = true;
    setLogoutPending(true);
    try {
      await logout();
      notify({ id: "auth", kind: "success", message: "notifications.loggedOut" });
      router.push("/login");
    } catch {
      notify({ id: "auth", kind: "error", message: "projects.logoutError" });
    } finally {
      loggingOut.current = false;
      setLogoutPending(false);
    }
  };

  // Hiệu ứng "Đang tải"
  if (isLoading) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-muted">
        <div className="animate-pulse text-muted-foreground" role="status">
          {t("projects.checking")}
        </div>
      </div>
    );
  }

  if (authError) {
    return (
      <main className="flex min-h-screen flex-col items-center justify-center gap-4 p-6 text-center">
        <p role="alert">{t("projects.checkError")}</p>
        <button
          className="rounded-lg bg-primary px-5 py-3 text-primary-foreground"
          onClick={() => {
            setAuthError(false);
            setIsLoading(true);
            setAttempt((value) => value + 1);
          }}
        >
          {t("projects.retry")}
        </button>
      </main>
    );
  }

  return (
    <main className="p-6 md:p-10 max-w-6xl mx-auto space-y-8">
      {/* HEADER BAR */}
      <div className="flex flex-wrap justify-between items-center gap-4 pb-6 border-b border-border">
        <div>
          <h1 className="text-3xl font-bold tracking-tight text-foreground">
            {t("projects.title")}
          </h1>
          <p className="mt-1 text-sm text-muted-foreground">
            {t("projects.signedIn")}{" "}
            <span className="font-semibold text-primary">{user?.displayName || user?.email}</span>
            {user?.displayName && (
              <span className="text-xs text-muted-foreground ml-1">({user?.email})</span>
            )}
          </p>
        </div>

        {/* THANH CÔNG CỤ */}
        <div className="flex flex-wrap items-center gap-3">
          <LanguageSwitcher />
          <ThemeSwitcher />
          <button
            onClick={handleLogout}
            disabled={logoutPending}
            className="px-4 py-2 text-sm bg-card border border-input text-foreground hover:bg-accent hover:text-destructive rounded-md transition-all shadow-sm disabled:opacity-50"
          >
            {t("projects.logout")}
          </button>
        </div>
      </div>

      {/* DANH SÁCH DỰ ÁN THỰC TẾ */}
      <ProjectList />

      {/* LIÊN KẾT NHANH SANG BẢN DEMO */}
      <div className="rounded-xl border border-border/60 bg-muted/30 p-4 flex flex-wrap items-center justify-between gap-4 text-xs text-muted-foreground">
        <span>{t("projects.demoNotice")}</span>
        <Link
          href="/editor-demo"
          className="font-medium text-primary hover:underline"
        >
          {t("projects.openDemo")} →
        </Link>
      </div>
    </main>
  );
}
