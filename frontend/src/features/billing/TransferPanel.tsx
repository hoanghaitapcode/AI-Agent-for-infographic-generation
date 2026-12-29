"use client";

import { useState } from "react";
import Image from "next/image";
import { Check, Copy } from "lucide-react";
import { useLocale } from "next-intl";
import type { Order } from "./api";
import s from "./billing.module.css";

export function TransferPanel({ order, seconds }: { order: Order; seconds: number }) {
  const locale = useLocale(), vi = locale === "vi";
  const [imageFailed, setImageFailed] = useState(false);
  const [copied, setCopied] = useState("");
  if (!order.transfer || seconds <= 0) return null;
  const { bank, account } = order.transfer;
  const params = new URLSearchParams({ acc: account, bank, amount: String(order.amount), des: order.invoice, template: "qronly" });
  async function copy(text: string) {
    try {
      await navigator.clipboard.writeText(text);
      setCopied(text);
    } catch { setCopied("!"); }
  }
  function detail(label: string, text: string, display = text) {
    return <div className={s.detail}>
      <span>{label}</span>
      <button type="button" onClick={() => void copy(text)}
        aria-label={(vi ? "Sao chép " : "Copy ") + label.toLowerCase()}>
        <b>{display}</b>
        {copied === text ? <Check size={15} /> : <Copy size={15} />}
      </button>
    </div>;
  }
  return <div className={s.transfer}>
    <div className={s.row}>
      <strong>{vi ? "Quét mã để nạp credit" : "Scan to top up"}</strong>
      <time className={s.countdown} aria-live="off" dateTime={new Date(order.expires).toISOString()}>
        {String(Math.floor(seconds / 60)).padStart(2,"0")}:{String(seconds % 60).padStart(2,"0")}
      </time>
    </div>
    {imageFailed
      ? <p className={s.warn}>{vi ? "Không tải được QR. Bạn có thể chuyển khoản theo thông tin bên dưới." : "QR unavailable. Use the transfer details below."}</p>
      : <Image className={s.qr} unoptimized width={224} height={224} referrerPolicy="no-referrer"
          src={"https://vietqr.app/img?" + params} alt={vi ? "Mã VietQR chuyển khoản" : "VietQR bank transfer"}
          onError={() => setImageFailed(true)} />}
    <div className={s.details}>
      {detail(vi ? "Số tiền" : "Amount", String(order.amount), order.amount.toLocaleString(locale) + " đ")}
      {detail(bank, account)}
      {detail(vi ? "Nội dung" : "Reference", order.invoice)}
    </div>
    <span role="status" className={s.hint}>
      {copied === "!" ? (vi ? "Hãy chọn và sao chép thủ công." : "Select and copy the text manually.")
        : copied ? (vi ? "Đã sao chép." : "Copied.") : (vi ? "Giữ nguyên số tiền và nội dung chuyển khoản." : "Use the exact amount and reference.")}
    </span>
  </div>;
}
