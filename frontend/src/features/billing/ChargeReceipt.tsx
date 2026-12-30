"use client";

import { useEffect, useState } from "react";
import { imageAPI } from "@/features/images/api";
import { sessionIdentity } from "@/features/auth/session-identity";
import { useLocale } from "next-intl";
import { ReceiptText } from "lucide-react";
import type { CreditCharge } from "./api";
import { refreshWallet } from "./wallet";
import s from "./billing.module.css";

export function ChargeReceipt({ jobId, charge: original }: { jobId?: string; charge?: CreditCharge }) {
  const [settled, setSettled] = useState<{ id: string; charge: CreditCharge }>();
  const charge = original?.state === "awaiting_cost" && settled && settled.id === jobId ? settled.charge : original;
  const locale = useLocale(), vi = locale === "vi";
  const state = charge?.state;
  useEffect(() => {
    if (state) refreshWallet();
  }, [state, jobId, charge?.chargedCredits, charge?.reservedCredits]);

  // Image polling ends on delivery. Costs may be reconciled later by the server.
  useEffect(() => {
    if (state !== "awaiting_cost" || !jobId) return;
    const c = new AbortController();
    const epoch = sessionIdentity.getSnapshot().epoch;
    let checking = false;
    async function check() {
      if (checking || !jobId || c.signal.aborted || sessionIdentity.getSnapshot().epoch !== epoch) return;
      checking = true;
      try {
        const job = await imageAPI.getJobStatus(jobId, AbortSignal.any([c.signal, AbortSignal.timeout(10000)]));
        if (c.signal.aborted || sessionIdentity.getSnapshot().epoch !== epoch || job.jobId !== jobId) return;
        const result = job.creditCharge;
        if (result?.state === "captured" || result?.state === "released") setSettled({ id: jobId, charge: result });
      } catch {
        // A failed read does not imply a release. Keep the last confirmed state.
      } finally { checking = false; }
    }
    const timer = setTimeout(check, 15000);
    const next = setInterval(check, 300000);
    window.addEventListener("focus", check);
    return () => {
      clearTimeout(timer);
      clearInterval(next);
      window.removeEventListener("focus", check);
      c.abort();
    };
  }, [state, jobId]);
  if (!charge) return null;
  const format = (amount: number) => amount.toLocaleString(locale) + " credit";
  const { reservedCredits, chargedCredits } = charge;
  const text = state === "released" ? (vi ? "Đã hoàn tạm giữ " : "Released ") + format(reservedCredits)
    : state === "captured" && chargedCredits != null ? (vi ? "Đã trừ " : "Charged ") + format(chargedCredits)
      + (reservedCredits > chargedCredits ? (vi ? " · Trả lại " : " · Returned ") + format(reservedCredits - chargedCredits) : "")
    : (state === "awaiting_cost" ? (vi ? "Chờ đối soát · Đang tạm giữ " : "Confirming cost · On hold ") : (vi ? "Đang tạm giữ " : "On hold ")) + format(reservedCredits);
  return <p className={s.receipt} role="status"><ReceiptText size={16} aria-hidden />{text}</p>;
}
