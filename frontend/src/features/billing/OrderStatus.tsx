"use client";

import { useEffect, useState } from "react";
import { useLocale } from "next-intl";
import Link from "next/link";
import { CheckCircle2, Clock3 } from "lucide-react";
import { APIError } from "@/lib/api/client";
import { sessionIdentity } from "@/features/auth/session-identity";
import { getOrder, streamOrder, type OrderEvent, type Order } from "./api";
import { updateWalletBalance } from "./wallet";
import { TransferPanel } from "./TransferPanel";
import s from "./billing.module.css";

export function orderLabel(o: Order, vi: boolean) {
  if (o.status === "review") return vi ? "Đang đối soát" : "Under review";
  if (o.credited) return vi ? "Đã cộng credit" : "Credited";
  if (o.status === "expired") return vi ? "Đơn đã hết hạn" : "Expired";
  if (o.status === "cancelled") return vi ? "Đơn đã hủy" : "Cancelled";
  return vi ? "Chờ xác nhận" : "Awaiting confirmation";
}

export function OrderStatus({ id, initial }: { id: string; initial?: Order }) {
  const locale = useLocale();
  const vi = locale === "vi";
  const [order, setOrder] = useState(initial);
  const [failure, setFailure] = useState<number>();
  const [request, setRequest] = useState({ manual: false });
  const [now, setNow] = useState(() => performance.now());
  const [checkAfter, setCheckAfter] = useState(0);
  const qr = !!order?.transfer && !order.credited;
  useEffect(() => {
    if (!qr) return;
    const timer = setInterval(() => setNow(performance.now()), 1000);
    return () => clearInterval(timer);
  }, [qr]);
  useEffect(() => {
    const controller = new AbortController();
    const epoch = sessionIdentity.getSnapshot().epoch;
    let timer: ReturnType<typeof setTimeout>;
    let closeStream: (() => void) | undefined;
    let retryStreamAt = 0;
    let retryUntil = initial?.deadline ?? performance.now() + 30000;
    function stop() {
      controller.abort();
      clearTimeout(timer);
      closeStream?.();
    }
    const unsubscribe = sessionIdentity.subscribe(() => {
      if (sessionIdentity.getSnapshot().epoch === epoch) return;
      stop();
      setOrder(undefined);
      setFailure(401);
    });

    function waitingForCredit(o: Order) {
      return !o.credited && (o.status === "pending" || o.status === "paid" || o.status === "expired") &&
        performance.now() < o.deadline + 60000;
    }
    function receive({ order: o, balance }: OrderEvent) {
      if (controller.signal.aborted) return;
      setOrder(o);
      retryUntil = o.deadline + 60000;
      setNow(performance.now());
      setFailure(undefined);
      if (o.credited) updateWalletBalance(balance);
      if (!waitingForCredit(o)) closeStream?.();
    }
    function connect(o: Order) {
      if (!waitingForCredit(o) || typeof EventSource === "undefined" || performance.now() < retryStreamAt) return false;
      try {
        const opened = performance.now();
        closeStream = streamOrder(id, receive, () => {
          if (controller.signal.aborted) return;
          closeStream = undefined;
          // Rotate healthy streams immediately. Poll during transport outages.
          retryStreamAt = performance.now() + (performance.now() - opened >= 40000 ? 0 : 15000);
          void check();
        });
        return true;
      } catch {
        return false;
      }
    }
    async function check(manual = false) {
      if (controller.signal.aborted) return;
      try {
        const o = await getOrder(id, controller.signal, manual);
        if (controller.signal.aborted) return;
        receive({ order: o });
        if (waitingForCredit(o) && !connect(o)) {
          timer = setTimeout(check, o.transfer ? 2000 : 4000);
        }
      } catch (error) {
        if (controller.signal.aborted) return;
        const status = error instanceof APIError ? error.status : 0;
        setFailure(status);
        if (status === 401 || status === 403 || status === 404) setOrder(undefined);
        else if (performance.now() < retryUntil) timer = setTimeout(check, 4000);
      }
    }
    if (request.manual || !initial || !connect(initial)) void check(request.manual);
    return () => { unsubscribe(); stop(); };
  }, [id, request, initial]);
  const waiting = order && !order.credited && (order.status === "pending" || order.status === "paid");
  const seconds = order ? Math.max(0, Math.ceil((order.deadline - now) / 1000)) : 0;
  const transferring = qr && seconds > 0;
  return <div className={s.panel} aria-live="polite">
    {order && transferring && <TransferPanel order={order} seconds={seconds} />}
    {order && !transferring && <>
      <div className={s.balance}>
        {order.credited ? <CheckCircle2 /> : <Clock3 />}
        <strong>{qr ? (vi ? "Mã QR đã hết hạn" : "QR code expired") : orderLabel(order, vi)}</strong>
        {order.credited ? "+" + order.amount.toLocaleString(locale) + " credit" : order.amount.toLocaleString(locale) + " đ"}
      </div>
      <div className={s.row}><span>{vi ? "Mã đơn" : "Invoice"}</span><strong>{order.invoice}</strong></div>
      {waiting && <p className={s.hint}>{vi ? "Nếu đã chuyển khoản, hãy chờ xác nhận. Đừng thanh toán lần hai." : "If you already transferred the money, wait for confirmation before paying again."}</p>}
      {order.status === "review" && <p>{vi ? "Lưu mã đơn để liên hệ hỗ trợ." : "Keep your invoice number for support."}</p>}
    </>}
    {!order && failure === undefined && <p>{vi ? "Đang kiểm tra đơn…" : "Checking order…"}</p>}
    {failure === 401 ? <Link className={s.link} href={"/login?next=" + encodeURIComponent("/billing/orders/" + id)}>{vi ? "Đăng nhập để xem đơn" : "Sign in to view order"}</Link>
      : <>
        {failure !== undefined && <p className={s.warn}>{vi ? "Chưa đọc được trạng thái đơn nạp." : "Could not retrieve order status."}</p>}
        {(waiting || failure !== undefined || order?.status === "review") && <button type="button"
          className={transferring ? s.primary : s.link} disabled={transferring && now < checkAfter}
          onClick={() => { setCheckAfter(performance.now() + 4000); setRequest({ manual: transferring }); }}>
          {transferring ? now < checkAfter ? (vi ? "Đang xác minh…" : "Verifying…") : (vi ? "Tôi đã chuyển khoản" : "I’ve transferred the money")
            : (vi ? "Kiểm tra lại" : "Check again")}
        </button>}
        {transferring && <p className={s.hint}>{vi ? "Ví tự cập nhật khi tiền về. Chỉ chuyển khoản một lần." : "Your wallet updates automatically. Transfer only once."}</p>}
      </>}
  </div>;
}
