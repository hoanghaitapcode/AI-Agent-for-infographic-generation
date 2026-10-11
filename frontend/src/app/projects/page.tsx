"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { getMe, logout, type User } from "@/features/auth";
import { APIError } from "@/lib/api/client";

export default function ProjectsPage() {
  const [user, setUser] = useState<User | null>(null);
  const [isLoading, setIsLoading] = useState(true);
  const [authError, setAuthError] = useState(false);
  const [attempt, setAttempt] = useState(0);
  const router = useRouter();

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
        else { setAuthError(true); setIsLoading(false); }
      });
    return () => controller.abort();
  }, [router, attempt]);

  // Xử lý nút Đăng xuất
  const handleLogout = async () => {
    try {
      await logout();
      router.push("/login");
    } catch {
      alert("Có lỗi khi đăng xuất");
    }
  };

  // Hiệu ứng "Đang tải" cực chuyên nghiệp
  if (isLoading) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-slate-50">
        <div className="animate-pulse text-slate-500" role="status">Đang kiểm tra phiên đăng nhập…</div>
      </div>
    );
  }

  if (authError) return <main className="flex min-h-screen flex-col items-center justify-center gap-4 p-6 text-center">
    <p role="alert">Không kiểm tra được phiên đăng nhập. Kiểm tra kết nối rồi thử lại.</p>
    <button className="rounded-lg bg-primary px-5 py-3 text-primary-foreground" onClick={() => { setAuthError(false); setIsLoading(true); setAttempt(value => value + 1); }}>Thử lại</button>
  </main>;

  return (
    <main className="p-8 max-w-4xl mx-auto">
      <div className="flex justify-between items-center mb-8 pb-4 border-b">
        <h1 className="text-2xl font-bold text-slate-800">Danh sách dự án</h1>

        {/* THANH CÔNG CỤ HIỂN THỊ THÔNG TIN NGƯỜI DÙNG */}
        <div className="flex items-center gap-4">
          <div className="text-sm">
            <span className="text-slate-500">Đang đăng nhập: </span>
            <span className="font-semibold text-emerald-600">{user?.displayName || user?.email}</span>
            {user?.displayName && <span className="text-xs text-slate-400 ml-1">({user?.email})</span>}
          </div>

          <button
            onClick={handleLogout}
            className="px-4 py-2 text-sm bg-white border border-slate-300 text-slate-700 hover:bg-slate-50 hover:text-red-600 rounded-md transition-all shadow-sm"
          >
            Đăng xuất
          </button>
        </div>
      </div>

      <div className="bg-white p-8 rounded-xl shadow-sm border border-slate-200 text-center">
        <div className="text-4xl mb-4">🎨</div>
        <h2 className="text-xl font-semibold mb-2">Trang làm việc của bạn</h2>
        <p className="text-slate-500">Các ảnh Infographic sẽ xuất hiện ở đây (Chúng ta sẽ làm ở Bước tiếp theo).</p>
        <Link className="mt-5 inline-block rounded bg-emerald-800 px-5 py-3 text-white" href="/editor-demo">Mở demo editor TV2</Link>
        <p className="mt-3 text-sm text-slate-600">Demo lưu trong trình duyệt, không lưu vào dự án thật; thay đổi chưa lưu sẽ mất khi đóng trang.</p>
      </div>
    </main>
  );
}
