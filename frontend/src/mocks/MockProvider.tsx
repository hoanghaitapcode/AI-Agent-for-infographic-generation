"use client";

import { useEffect, useState, type ReactNode } from "react";

const enabled = process.env.NODE_ENV === "development" && process.env.NEXT_PUBLIC_API_MOCKING === "enabled";

export function MockProvider({ children }: { children: ReactNode }) {
  const [ready, setReady] = useState(!enabled);
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    if (!enabled) return;
    let active = true;
    import("./browser").then(({ startMockWorker }) => startMockWorker()).then(() => {
      if (active) setReady(true);
    }).catch(() => { if (active) setFailed(true); });
    return () => { active = false; };
  }, []);
  if (!ready) return <div className="flex min-h-screen items-center justify-center p-6 text-center" role={failed ? "alert" : "status"}>
    {failed ? "Không khởi tạo được API mock. Kiểm tra mockServiceWorker.js rồi tải lại trang." : "Đang chuẩn bị môi trường demo…"}
  </div>;
  return <>{enabled && <div className="bg-amber-100 px-4 py-2 text-center text-xs text-amber-950" role="status">Chế độ phát triển: Auth dùng dữ liệu mock, không tạo tài khoản thật.</div>}{children}</>;
}
