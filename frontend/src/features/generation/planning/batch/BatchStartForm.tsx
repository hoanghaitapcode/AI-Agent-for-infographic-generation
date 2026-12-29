"use client";

import { useState } from "react";
import { StylePicker } from "../../StylePicker";
import { useLocale, useTranslations } from "next-intl";
import { Button } from "@/components/ui/button";
import { QuoteSummary, useQuote } from "@/features/billing/QuoteSummary";
import { useCapability } from "@/features/images/useCapability";
import {
  ImageBillingSelect, imageBillingCopy, resolveImageBilling, selectImageBillingSource,
  type ImageBilling, type ImageBillingSelection,
} from "@/features/image-billing";
import { isImageProvider } from "@/features/image-billing/payload";
import { useImageCredentials } from "@/features/image-billing/useImageCredentials";
import type { BatchCapability, BatchInput, StartRequest } from "./api";
import styles from "./batch.module.css";

export function BatchStartForm({
  projectId, artifactId, startInput,
  capability, accountScope, pending, count, busy, canStart, message, credentialRejected, clearError, onCancel, onConfirm,
}: {
  projectId: string;
  artifactId: string;
  startInput: BatchInput | null;
  capability: BatchCapability;
  accountScope: string | null;
  pending: StartRequest | null;
  count: number;
  busy: boolean;
  canStart: boolean;
  message: string | null;
  credentialRejected: boolean;
  clearError: () => void;
  onCancel: () => void;
  onConfirm: (billing: ImageBilling, styleId?: string, quoteToken?: string) => void;
}) {
  const t = useTranslations("batch");
  const [styleId, setStyleId] = useState<string>();
  const labels = imageBillingCopy[useLocale() === "vi" ? "vi" : "en"];
  const providers = Array.isArray(capability.byokProviders) ? capability.byokProviders.filter(isImageProvider) : [];
  const platform = capability.providerMode === "real" || capability.providerMode === "mock";
  const credentials = useImageCredentials(accountScope, providers.length > 0);
  // This is a new, independent choice. Never inherit Generate/Edit or auto-select a personal key.
  const [choice, setChoice] = useState<ImageBillingSelection>(() =>
    selectImageBillingSource(platform ? "platform" : providers[0] ?? "platform"));
  const unavailable = choice.source === "user" && !providers.includes(choice.provider);
  const resolution = resolveImageBilling(choice, credentials.state, platform);
  // A lost-response retry is the original request, even after admission or key availability changes.
  const billing = pending ? pending.imageBilling ?? { source: "platform" as const }
    : unavailable || credentialRejected ? null : resolution.billing;
  const displayed = pending ? billing : choice;
  const live = displayed?.source === "user" || capability.providerMode === "real";
  const onDemand = !pending && !!accountScope && billing?.source === "platform" && capability.providerMode === "real";
  const imageCapability = useCapability();
  const quote = useQuote(onDemand && startInput ? {
    operation: "batch", projectId, artifactId, input: { ...startInput, ...(styleId && { styleId }) },
  } : null, displayed?.source === "user", imageCapability);
  return <>
    <StylePicker batch options={capability.styles} disabled={busy || !!pending} value={pending ? pending.styleId : styleId}
      onChange={next => { clearError(); setStyleId(next); }} />
    <div className={styles.billing}>
      {pending && billing?.source === "user"
        ? <p>{t("lockedSource", { source: t("personalSource", { provider: labels.providers[billing.provider] }) })}</p>
        : !pending && (providers.length > 0 || choice.source === "user")
          ? <ImageBillingSelect hideUnavailable labels={labels} value={choice}
            onChange={next => { clearError(); setChoice(next); }}
            credentials={credentials.state} availableProviders={providers} platformAvailable={platform}
            providerUnavailable={t("errors.generation_unavailable")} disabled={busy}
            error={credentialRejected ? message ?? undefined : undefined}
            onRetryCredentials={() => { credentials.retry(); clearError(); }} />
          : live && <p>{labels.platformBilling}</p>}
      {!pending && choice.source === "user" && resolution.issue === "missingCredential" &&
        <p className={styles.note}>{t("addKeyHint")}</p>}
      {!pending && providers.length > 0 && <p className={styles.note}>{t("oneSource")}</p>}
    </div>
    <ul className={styles.facts}>
      <li>{t(live ? "startMode.real" : "startMode.mock")}</li>
      <li>{t("startOutput")}</li>
      <li>{t("startSource")}</li>
    </ul>
    {!pending && <QuoteSummary quote={quote} />}
    {message && !credentialRejected && <p className={styles.dialogError} role="alert">{message}</p>}
    <div className={styles.dialogActions}>
      <Button type="button" variant="outline" disabled={busy} onClick={onCancel}>{t("cancel")}</Button>
      <Button type="button" disabled={busy || !canStart || !billing || (onDemand && quote.blocked)}
        onClick={() => { if (billing) onConfirm(billing, pending ? pending.styleId : styleId, onDemand ? quote.token : undefined); }}>
        {t(busy ? "starting" : "startConfirm", { count })}
        {!busy && onDemand && quote.credits && ` · ${quote.credits}`}
      </Button>
    </div>
  </>;
}
