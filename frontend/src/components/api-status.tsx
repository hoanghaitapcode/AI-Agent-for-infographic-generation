"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { getHealth } from "@/lib/api/health";
import { createTimedRequest } from "@/lib/api/request";

export function ApiStatus() {
  const [result, setResult] = useState({ ok: false, message: "Chưa kiểm tra kết nối." });
  const [loading, setLoading] = useState(true);
  const sequence = useRef(0);

  const check = useCallback(() => {
    const id = ++sequence.current;
    const request = createTimedRequest(5000);
    return getHealth(request.signal).then(health => {
      if (id !== sequence.current) return;
      request.signal.throwIfAborted();
      setResult({ ok: true, message: `Đã kết nối Go API · ${health.service}` });
    }).catch(() => {
      if (id !== sequence.current) return;
      setResult({ ok: false, message: "Chưa kết nối được. Kiểm tra backend và API_INTERNAL_URL." });
    }).finally(() => { request.finish(); if (id === sequence.current) setLoading(false); });
  }, []);

  useEffect(() => {
    const currentSequence = sequence;
    void check();
    return () => { ++currentSequence.current; };
  }, [check]);

  function recheck() {
    setLoading(true);
    void check();
  }

  return <section className="mt-8 rounded-2xl border border-slate-200 bg-white p-6">
    <h2 className="text-lg font-semibold">Kiểm tra Frontend → Backend</h2>
    <p role="status" className={`mt-3 text-sm ${result.ok ? "text-emerald-800" : "text-slate-600"}`}>{result.message}</p>
    <button onClick={recheck} disabled={loading} className="mt-5 rounded-lg bg-emerald-800 px-4 py-2.5 text-sm font-medium text-white hover:bg-emerald-900 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-emerald-700 disabled:opacity-50">{loading ? "Đang kiểm tra…" : "Kiểm tra lại"}</button>
  </section>;
}
