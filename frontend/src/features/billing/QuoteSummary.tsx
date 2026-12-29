"use client";

import { useEffect, useState } from "react";
import { useLocale } from "next-intl";
import { APIError } from "@/lib/api/client";
import type { CapabilityState } from "@/features/images/useCapability";
import { type Quote, type QuoteRequest, quote as fetchQuote } from "./api";
import { useWallet, refreshWallet } from "./wallet";
import { WalletButton } from "./WalletButton";
import s from "./billing.module.css";

type Result = { key: string; value?: Quote; error?: string };

export function useQuote(request: QuoteRequest | null, byok: boolean, capability: CapabilityState) {
  const locale = useLocale();
  const active = !!request && !byok && !!capability.billing && capability.providerMode === "real";
  const { data, epoch, failed } = useWallet(active);
  const [nonce, setNonce] = useState(0);
  const [result, setResult] = useState<Result>();
  // Key the displayed token by every input, even during the debounce window.
  const payload = active && data?.spendingEnabled ? JSON.stringify(request) : "";
  const key = epoch + "/" + nonce + "/" + payload;
  if (result && result.key !== key) setResult(undefined);
  const current = result?.key === key ? result : undefined;
  useEffect(() => {
    if (!payload) return;
    const c = new AbortController();
    let expiry: ReturnType<typeof setTimeout>;
    const timer = setTimeout(async () => {
      try {
        const value = await fetchQuote(JSON.parse(payload), c.signal);
        if (c.signal.aborted) return;
        setResult({ key, value });
        expiry = setTimeout(() => setResult({ key, error: "quote_expired" }), Math.max(0, value.expires - Date.now()));
      } catch (e) {
        if (!c.signal.aborted) setResult({ key, error: e instanceof APIError ? e.code : "invalid" });
      }
    }, 400);
    return () => { c.abort(); clearTimeout(timer); clearTimeout(expiry); };
  }, [key, payload]);
  const value = current?.value;
  const missing = value && data ? Math.max(0, value.total - data.available) : 0;
  const insufficient = !!value && !!data && data.available < value.lines[0].credits;
  const checking = !byok && !!request && capability.status !== "ready";
  const refresh = () => {
    if (capability.status === "error") capability.retry();
    refreshWallet();
    setNonce(v => v + 1);
  };
  return { active, byok, value, checking, missing, insufficient, account: data, refresh,
    blocked: checking || (active && (!value || insufficient)), token: value?.token,
    credits: value ? value.total.toLocaleString(locale) + " credit" : undefined,
    error: capability.status === "error" || failed ? "unavailable" : data && !data.spendingEnabled ? "paused" : current?.error };
}

export function QuoteSummary({ quote: q }: { quote: ReturnType<typeof useQuote> }) {
  const locale = useLocale(), vi = locale === "vi";
  if (q.byok) return <p className={s.hint}>{vi ? "Dùng API cá nhân. Nhà cung cấp tính phí trực tiếp, ví InfoCraft không bị trừ credit." : "Your provider bills your API key directly. No InfoCraft credits are used."}</p>;
  if (!q.active && !q.checking) return null;
  // Keep the open payment sheet alive even if the quote expires during checkout.
  return <div className={s.quote}>
    <QuoteBody quote={q} />
    {q.account?.topupsEnabled && <WalletButton topup hidden={!q.missing} />}
  </div>;
}

function QuoteBody({ quote: q }: { quote: ReturnType<typeof useQuote> }) {
  const locale = useLocale(), vi = locale === "vi";
  const { value, account, error } = q;
  if (error) {
    const message = error === "quote_expired" ? (vi ? "Báo giá đã hết hạn." : "Quote expired.")
      : error === "paused" ? (vi ? "Tạm dừng thanh toán bằng credit." : "Credit spending is paused.")
      : error === "prompt_budget_exceeded" ? (vi ? "Mô tả quá dài. Hãy rút gọn để xem giá." : "Shorten the prompt to get a quote.")
      : error === "content_changed" || error === "revision_conflict" ? (vi ? "Nội dung đã thay đổi. Hãy tải lại bản mới nhất." : "Content changed. Reload the latest draft.")
      : (vi ? "Chưa lấy được báo giá. Bạn chưa bị trừ credit." : "Could not get a quote. No credits were used.");
    return <div className={s.warn} role="alert">{message} <button type="button" className={s.link} onClick={q.refresh}>{vi ? "Cập nhật báo giá" : "Refresh quote"}</button></div>;
  }
  if (!value || !account) return <p role="status" className={s.hint}>{vi ? "Đang tính chi phí…" : "Calculating cost…"}</p>;
  const line = value.lines[0], batch = value.lines.length > 1;
  const row = (label: string, n: number) => <div key={label} className={s.row}><span>{label}</span><b>{n.toLocaleString(locale)}</b></div>;
  return <>
    <div className={s.row} aria-live="polite"><strong>{vi ? "Tối đa" : "Maximum"}</strong><strong>{q.credits}</strong></div>
    <details><summary>{vi ? "Chi tiết báo giá" : "Price breakdown"}</summary>
      {batch ? value.lines.map((item, i) => row((vi ? "Trang " : "Page ") + (i + 1), item.credits)) : <>
        {row(vi ? "Giá ảnh" : "Base cost", line.base)}
        {line.edit > 0 && row(vi ? "Phụ phí ảnh nguồn" : "Reference image", line.edit)}
        {row(vi ? "Phụ phí mô tả" : "Prompt surcharge", line.prompt)}
      </>}
      <p className={s.hint}>{vi ? "Có hiệu lực đến " : "Valid until "}{new Date(value.expires).toLocaleTimeString(locale)}</p>
    </details>
    {batch && <p className={s.hint}>{vi ? "Tạm giữ riêng từng trang. Các trang sau có thể tạm dừng nếu thiếu credit." : "Credits are held per page. Later pages may pause if credits run low."}</p>}
    {q.missing ? <>
      <p className={s.warn}>{vi ? "Còn thiếu " : "Short by "}{q.missing.toLocaleString(locale)} credit{batch && (vi ? " cho toàn bộ các trang" : " for all pages")}.</p>
      {!account.topupsEnabled && <p>{vi ? "Tạm dừng nạp tiền." : "Top-ups are paused."}</p>}
    </> : <p className={s.hint}>{vi ? "Sau khi tạm giữ tối đa còn " : "After maximum hold, "}{(account.available - value.total).toLocaleString(locale)} credit. {vi ? "Phần dư được trả lại vào ví." : "Any unused amount is returned."}</p>}
  </>;
}
