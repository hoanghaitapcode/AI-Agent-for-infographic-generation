"use client";

import { useState } from "react";
import { StylePicker } from "../../StylePicker";
import { useLocale, useTranslations } from "next-intl";
import { Button } from "@/components/ui/button";
import {
  ImageBillingSelect, imageBillingCopy, resolveImageBilling, selectImageBillingSource,
  type ImageBilling, type ImageBillingSelection,
} from "@/features/image-billing";
import { isImageProvider } from "@/features/image-billing/payload";
import { useImageCredentials } from "@/features/image-billing/useImageCredentials";
import { formatPriceVnd, getImageDimensions, getImagePriceVnd } from "@/features/images/sizes";
import type { GuidedDesign, GuidedSettings, GuidedGeneration, BatchCapability, StartRequest } from "./api";
import styles from "./batch.module.css";

export function BatchStartForm({
  design, capability, accountScope, pending, count, busy, canStart, message, credentialRejected, clearError, onCancel, onConfirm,
}: {
  design?: GuidedDesign | null;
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
  onConfirm: (billing: ImageBilling, styleId?: string, config?: GuidedGeneration) => void;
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
  const live = displayed?.source === "user" || (pending?.providerMode ?? capability.providerMode) === "real";
  const g = useTranslations("generation");
  const [single, setSingle] = useState<Extract<GuidedSettings, {resolution:"1k"}>>({
    aspectRatio:"1:1", resolution:"1k", quality:"low",
  });
  const personal = displayed?.source === "user";
  const settings: GuidedSettings = pending?.settings ?? (personal && displayed.provider === "gemini"
    ? {aspectRatio:"2:3",resolution:"auto",quality:"auto"}
    : count > 1 ? {aspectRatio:"2:3",resolution:"1k",quality:"low"} : single);
  const fixed = busy || !!pending || count > 1 || settings.resolution === "auto";
  const size = settings.resolution === "auto" ? null : getImageDimensions(settings.aspectRatio, settings.resolution);
  const selectedDesign = pending?.design ?? design;
  return <>
    {!selectedDesign && <StylePicker batch options={capability.styles} disabled={busy || !!pending} value={pending ? pending.styleId : styleId} onChange={setStyleId} />}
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
    {selectedDesign && <div className="grid gap-3 text-sm">
      <p>{[selectedDesign.layoutId, selectedDesign.variantId, selectedDesign.styleId].filter(Boolean).join(" / ")}</p>
      <div className="grid gap-2 sm:grid-cols-3">
        <label>{g("aspectRatio")}
          <select className="block w-full rounded border bg-background p-2" disabled={fixed} value={settings.aspectRatio}
            onChange={e => setSingle({...single,aspectRatio:e.target.value as typeof single.aspectRatio})}>
            {["1:1","3:2","2:3"].map(id => <option key={id}>{id}</option>)}
          </select>
        </label>
        <label>{g("resolution")}
          <select className="block w-full rounded border bg-background p-2" disabled><option>{settings.resolution.toUpperCase()}</option></select>
        </label>
        <label>{g("quality")}
          <select className="block w-full rounded border bg-background p-2" disabled={fixed} value={settings.quality}
            onChange={e => setSingle({...single,quality:e.target.value as typeof single.quality})}>
            {["low","medium","high","auto"].map(id => id === "auto" && settings.quality !== id ? null :
              <option key={id} value={id}>{t(`quality.${id}`)}</option>)}
          </select>
        </label>
      </div>
      <p>{size ?? t("providerAuto")}</p>
      <strong>{t("startConfirm",{count})} / {personal ? "BYOK / " + labels.providers[displayed.provider] :
        labels.platform + " / " + (live ? "GPTi2" : t("mode.mock"))}</strong>
      <p>{g("estimatedPrice")} {personal ? t("externalCost") :
        size && settings.quality !== "auto" && formatPriceVnd(live ? count * getImagePriceVnd(size, settings.quality) : 0)}</p>
    </div>}
    <ul className={styles.facts}>
      <li>{t(live ? "startMode.real" : "startMode.mock")}</li>
      <li>{t("startOutput")}</li>
      <li>{t("startSource")}</li>
    </ul>
    {message && !credentialRejected && <p className={styles.dialogError} role="alert">{message}</p>}
    <div className={styles.dialogActions}>
      <Button type="button" variant="outline" disabled={busy} onClick={onCancel}>{t("cancel")}</Button>
      <Button type="button" disabled={busy || !canStart || !billing} onClick={() => { if (billing) onConfirm(billing, selectedDesign ? undefined : pending ? pending.styleId : styleId,
          selectedDesign ? {design:selectedDesign, settings} : undefined); }}>
        {t(busy ? "starting" : "startConfirm", { count })}
      </Button>
    </div>
  </>;
}
