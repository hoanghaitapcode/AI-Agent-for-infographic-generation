"use client";

import { useEffect, useState } from "react";
import { getHealth } from "@/lib/api/health";

export function ApiStatus() {
  const [result, setResult] = useState({ ok: false, message: "Chưa kiểm tra kết nối." });
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    const controller = new AbortController();
    void getHealth(controller.signal)
      .then((health) => setResult({ ok: true, message: `Đã kết nối Go API · ${health.service}` }))
      .catch((error: Error) => { if (error.name !== "AbortError") setResult({ ok: false, message: "Chạy npm run api:dev để kết nối backend." }); });
    return () => controller.abort();
  }, []);

  async function check() {
    setLoading(true);
    try {
      const health = await getHealth(AbortSignal.timeout(5000));
      setResult({ ok: true, message: `Đã kết nối Go API · ${health.service}` });
    } catch {
      setResult({ ok: false, message: "Chưa kết nối được. Kiểm tra backend và API_INTERNAL_URL." });
    } finally { setLoading(false); }
  }

  return <section className="mt-8 rounded-2xl border border-slate-200 bg-white p-6">
    <h2 className="text-lg font-semibold">Kiểm tra Frontend → Backend</h2>
    <p role="status" className={`mt-3 text-sm ${result.ok ? "text-emerald-800" : "text-slate-600"}`}>{result.message}</p>
    <button onClick={() => void check()} disabled={loading} className="mt-5 rounded-lg bg-emerald-800 px-4 py-2.5 text-sm font-medium text-white hover:bg-emerald-900 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-emerald-700 disabled:opacity-50">{loading ? "Đang kiểm tra…" : "Kiểm tra lại"}</button>
  </section>;
}
