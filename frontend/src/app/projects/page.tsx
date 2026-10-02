"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { apiClient } from "@/lib/api/client";

interface User {
  id: string | number;
  email: string;
}

export default function ProjectsPage() {
  const [user, setUser] = useState<User | null>(null);
  const [isLoading, setIsLoading] = useState(true);
  const router = useRouter();

  // Chạy 1 lần duy nhất ngay khi mở trang Projects
  useEffect(() => {
    // 1. Mang thẻ Cookie đi gõ cửa hàm GET /me ở Backend
    apiClient<{ user: User }>("/api/v1/auth/me")
      .then((data) => {
        // Backend xác nhận hợp lệ, cho phép vào trang!
        setUser(data.user);
        setIsLoading(false);
      })
      .catch((err) => {
        // 2. Nếu Backend báo "Unauthorized" (do chưa đăng nhập hoặc Cookie hết hạn)
        // Lập tức bắt xe ôm đuổi người dùng về trang Đăng nhập
        console.error("Chưa đăng nhập:", err);
        router.push("/login");
      });
  }, [router]);

  // Xử lý nút Đăng xuất
  const handleLogout = async () => {
    try {
      // Gọi API POST /logout, Backend sẽ lập tức phá hủy Cookie
      await apiClient("/api/v1/auth/logout", { method: "POST" });

      // Chuyển hướng về trang Đăng nhập
      router.push("/login");
    } catch {
      alert("Có lỗi khi đăng xuất");
    }
  };

  // Hiệu ứng "Đang tải" cực chuyên nghiệp
  if (isLoading) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-slate-50">
        <div className="animate-pulse text-slate-500">Đang kiểm tra thẻ ra vào...</div>
      </div>
    );
  }

  return (
    <main className="p-8 max-w-4xl mx-auto">
      <div className="flex justify-between items-center mb-8 pb-4 border-b">
        <h1 className="text-2xl font-bold text-slate-800">Danh sách dự án</h1>

        {/* THANH CÔNG CỤ HIỂN THỊ THÔNG TIN NGƯỜI DÙNG */}
        <div className="flex items-center gap-4">
          <div className="text-sm">
            <span className="text-slate-500">Đang đăng nhập: </span>
            <span className="font-semibold text-emerald-600">{user?.email}</span>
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
      </div>
    </main>
  );
}
