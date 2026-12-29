"use client";

import { useEffect } from "react";
import { useLocale } from "next-intl";
import { ReceiptText } from "lucide-react";
import type { CreditCharge } from "./api";
import { refreshWallet } from "./wallet";
import s from "./billing.module.css";

export function ChargeReceipt({ charge }: { charge?: CreditCharge }) {
  const locale = useLocale(), vi = locale === "vi";
  const state = charge?.state;
  useEffect(() => {
    if (state) refreshWallet();
  }, [state, charge?.chargedCredits, charge?.reservedCredits]);
  if (!charge) return null;
  const format = (amount: number) => amount.toLocaleString(locale) + " credit";
  const { reservedCredits, chargedCredits } = charge;
  const text = state === "released" ? (vi ? "Đã hoàn tạm giữ " : "Released ") + format(reservedCredits)
    : state === "captured" && chargedCredits != null ? (vi ? "Đã trừ " : "Charged ") + format(chargedCredits)
      + (reservedCredits > chargedCredits ? (vi ? " · Trả lại " : " · Returned ") + format(reservedCredits - chargedCredits) : "")
    : (vi ? "Đang tạm giữ " : "On hold ") + format(reservedCredits);
  return <p className={s.receipt} role="status"><ReceiptText size={16} aria-hidden />{text}</p>;
}
