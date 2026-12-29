"use client";

import { useEffect, useRef, useState } from "react";
import { useLocale } from "next-intl";
import { ArrowUpRight, Plus, Wallet } from "lucide-react";
import { Sheet, SheetContent, SheetDescription, SheetTitle, SheetTrigger } from "@/components/ui/sheet";
import { sessionIdentity } from "@/features/auth/session-identity";
import { useCapability } from "@/features/images/useCapability";
import { createOrder, history, type Account, type HistoryPage, type Order } from "./api";
import { refreshWallet, useWallet } from "./wallet";
import { OrderStatus, orderLabel } from "./OrderStatus";
import s from "./billing.module.css";

export function WalletButton({ topup = false, hidden = false }: { topup?: boolean; hidden?: boolean }) {
  const locale = useLocale(), vi = locale === "vi";
  const { billing } = useCapability();
  const { data, failed, epoch, userId } = useWallet(!!billing);
  if (!billing || !userId) return null;
  const label = vi ? "Nạp credit" : "Top up";
  return <Sheet key={epoch} onOpenChange={open => { if (open) refreshWallet(); }}>
    <SheetTrigger asChild>
      <button type="button" hidden={hidden} className={topup ? s.primary : s.chip} aria-label={topup ? label :
        (vi ? "Ví credit" : "Credit wallet") + (data ? ", " + data.available.toLocaleString(locale) + " credit" : "")}>
        <Wallet size={17} aria-hidden />
        {topup ? label : data ? <span>{data.available.toLocaleString(locale)}<span className={s.unit}> credit</span></span> : vi ? "Ví" : "Wallet"}
        {!topup && data?.topupsEnabled && <Plus className={s.add} size={15} aria-hidden />}
      </button>
    </SheetTrigger>
    <SheetContent className="app-theme z-[110] w-full max-w-[27rem] gap-4 overflow-y-auto bg-card text-foreground motion-reduce:animate-none">
      <SheetTitle className="pr-10 text-xl font-bold">{vi ? "Ví credit" : "Credit wallet"}</SheetTitle>
      <SheetDescription className="sr-only">{vi ? "Số dư, nạp tiền và lịch sử giao dịch" : "Balance, top-up and transactions"}</SheetDescription>
      {data ? <WalletPanel data={data} /> : failed
        ? <button type="button" className={s.link} onClick={refreshWallet}>{vi ? "Tải lại số dư" : "Reload balance"}</button>
        : <p role="status">{vi ? "Đang tải…" : "Loading…"}</p>}
    </SheetContent>
  </Sheet>;
}

function WalletPanel({ data }: { data: Account }) {
  const locale = useLocale(), vi = locale === "vi";
  const [order, setOrder] = useState<Awaited<ReturnType<typeof createOrder>>>();
  const [sent, setSent] = useState(false);
  const [amount, setAmount] = useState(String(Math.max(data.min, Math.min(50000, data.max))));
  const [error, setError] = useState(false);
  const [busy, setBusy] = useState(false);
  const attempt = useRef<{ amount: number; key: string } | null>(null);
  const sending = useRef<AbortController | null>(null);
  useEffect(() => () => sending.current?.abort(), []);
  const value = /^\d+$/.test(amount) ? Number(amount) : 0;
  const valid = Number.isSafeInteger(value) && value >= data.min && value <= data.max;
  const money = (n: number) => n.toLocaleString(locale) + " đ";
  async function submit() {
    if (sending.current || !valid || !data.topupsEnabled) return;
    const controller = new AbortController();
    const epoch = sessionIdentity.getSnapshot().epoch;
    sending.current = controller;
    setBusy(true);
    setError(false);
    try {
      if (attempt.current?.amount !== value) attempt.current = { amount: value, key: crypto.randomUUID() };
      const result = await createOrder(value, attempt.current.key, data.paymentEnvironment, controller.signal);
      if (controller.signal.aborted || sessionIdentity.getSnapshot().epoch !== epoch) return;
      attempt.current = null;
      setOrder(result);
    } catch {
      if (!controller.signal.aborted) setError(true);
    } finally {
      sending.current = null;
      if (!controller.signal.aborted) setBusy(false);
    }
  }
  function inspect(o: Order) { setOrder({ order: o, checkout: null }); setSent(true); }
  return <div className={s.panel}>
    <div className={s.balance}>
      <div className={s.row}><span>{vi ? "Khả dụng" : "Available"}</span>{data.paymentEnvironment === "sandbox" && <small>SePay Sandbox</small>}</div>
      <strong>{data.available.toLocaleString(locale)} credit</strong>
      <small>{vi ? "Đang tạm giữ" : "On hold"} · {data.held.toLocaleString(locale)} credit</small>
    </div>
    {order ? <>
      {order.checkout && !sent && data.topupsEnabled ?
        <form className={s.panel} method="post" target="_blank" rel="noopener noreferrer" action={order.checkout.action}
          onSubmit={event => {
            // A portal still bubbles through the Studio form in the React tree.
            event.stopPropagation();
            window.setTimeout(() => setSent(true), 0);
          }}>
          {order.checkout.fields.map(field => <input key={field.name} type="hidden" name={field.name} value={field.value} />)}
          <div className={s.row}><span>{vi ? "Mã đơn" : "Invoice"}</span><b>{order.order.invoice}</b></div>
          <p className={s.hint}>{vi ? "Trang chuyển khoản sẽ mở ở tab mới. Giữ tab này để theo dõi đơn." : "Checkout opens in a new tab. Keep this one open to track payment."}</p>
          <button className={s.primary} type="submit">{vi ? "Chuyển khoản" : "Transfer"} {money(order.order.amount)} · SePay <ArrowUpRight size={16}/></button>
        </form>
        : <OrderStatus initial={sent ? undefined : order.order} id={order.order.id} key={order.order.id} />}
      <button type="button" className={s.link} onClick={() => { setOrder(undefined); setSent(false); }}>{vi ? "Quay lại ví" : "Back to wallet"}</button>
    </> : data.topupsEnabled ?
      <form className={s.panel} onSubmit={e => { e.stopPropagation(); e.preventDefault(); void submit(); }}>
        <div><h3 className="text-base font-bold">{vi ? "Nạp qua chuyển khoản" : "Bank transfer"}</h3>
          <p className={s.hint}>{(1000).toLocaleString(locale)} đ = {(1000).toLocaleString(locale)} credit</p></div>
        <label>{vi ? "Số tiền (VND)" : "Amount (VND)"}
          <input className={s.amount} required inputMode="numeric" value={amount} maxLength={16} disabled={busy}
            onChange={e => setAmount(e.target.value)} aria-invalid={!valid} aria-describedby="topup-limits" />
        </label>
        <div className={s.choices}>{[20000,50000,100000].filter(n => n >= data.min && n <= data.max).map(n =>
          <button type="button" className={s.choice} disabled={busy} aria-pressed={value === n} key={n} onClick={() => setAmount(String(n))}>{money(n)}</button>)}</div>
        <p className={valid ? s.hint : s.warn} id="topup-limits">{money(data.min)} – {money(data.max)}</p>
        {error && <p role="alert" className={s.warn}>{vi ? "Chưa xác nhận được đơn. Thử lại cùng số tiền hoặc kiểm tra danh sách đơn." : "Order unconfirmed. Retry the same amount or check your orders."}</p>}
        <button type="submit" className={s.primary} disabled={busy || !valid}>
          {busy ? (vi ? "Đang tạo đơn…" : "Creating order…") : (vi ? "Tạo đơn nạp" : "Create top-up") + (valid ? " · " + money(value) : "")}
        </button>
      </form> : <p className={s.warn}>{vi ? "Tạm dừng nạp tiền." : "Top-ups are paused."}</p>}
    <Transactions key={[data.available, data.held, order?.order.id].join("/")} inspect={inspect} />
  </div>;
}

function Transactions({ inspect }: { inspect: (o: Order) => void }) {
  const locale = useLocale(), vi = locale === "vi";
  const [type, setType] = useState<"orders" | "entries">("entries");
  const [offset, setOffset] = useState(0);
  const [retry, setRetry] = useState(0);
  const [page, setPage] = useState<HistoryPage | null>();
  function load(n: number) { setPage(undefined); setOffset(n); setRetry(v => v + 1); }
  useEffect(() => {
    const c = new AbortController();
    history(type, offset, c.signal).then(result => {
      if (!c.signal.aborted) setPage(result);
    }).catch(() => { if (!c.signal.aborted) setPage(null); });
    return () => c.abort();
  }, [type, offset, retry]);
  const labels = vi ? { grant: "Nạp credit", capture: "Đã sử dụng", release: "Hoàn tạm giữ", hold: "Tạm giữ" }
    : { grant: "Top-up", capture: "Charged", release: "Released", hold: "On hold" };
  return <section className={s.ledger}>
    <div className={s.choices}>
      {(["entries", "orders"] as const).map(k => <button type="button" className={s.tab} key={k} aria-pressed={type === k}
        onClick={() => { setType(k); load(0); }}>{k === "orders" ? vi ? "Đơn nạp" : "Top-ups" : vi ? "Giao dịch" : "Transactions"}</button>)}
    </div>
    {page === null ? <button className={s.link} type="button" onClick={() => load(offset)}>{vi ? "Thử lại" : "Retry"}</button>
      : !page ? <p className={s.hint}>…</p> : !page.items.length ? <p className={s.hint}>{vi ? "Chưa có giao dịch." : "No transactions."}</p>
      : <ul>{page.items.map(item => <li key={item.id}>
        {"invoice" in item ? <button type="button" className={s.row + " w-full text-left"} onClick={() => inspect(item)}>
          <span>{orderLabel(item, vi)} ↗</span><b>{item.amount.toLocaleString(locale)} đ</b></button>
          : <div className={s.row}><span>{labels[item.kind]}</span><b>{item.change > 0 && "+"}{item.change.toLocaleString(locale)} credit</b></div>}
        <small className={s.hint}>{new Date(item.created).toLocaleString(locale)}{"invoice" in item && " · " + item.invoice}</small>
      </li>)}</ul>}
    <div className={s.row}>
      {offset > 0 && <button type="button" className={s.link} onClick={() => load(offset - 10)}>{vi ? "Trang trước" : "Previous"}</button>}
      {page?.more && <button type="button" className={s.link} onClick={() => load(offset + 10)}>{vi ? "Trang sau" : "Next"}</button>}
    </div>
  </section>;
}
