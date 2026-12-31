"use client";

import { useEffect, useLayoutEffect, useRef, useState } from "react";
import Link from "next/link";
import { useLocale, useTranslations } from "next-intl";
import { Check, CirclePause, CirclePlay, ImagePlus, RefreshCw, RotateCcw, Save, Square } from "lucide-react";
import { Button } from "@/components/ui/button";
import { WalletButton } from "@/features/billing/WalletButton";
import { Modal } from "@/components/common/Modal";
import { artifactRoute } from "@/features/artifacts/types";
import { imageBillingCopy, type ImageBilling } from "@/features/image-billing";
import { BatchStartForm } from "./BatchStartForm";
import { assetUrl, type BatchCapability, type BatchPage, type GenerationBatch } from "./api";
import { useGenerationBatch } from "./useGenerationBatch";
import styles from "./batch.module.css";

const knownErrors = [
  "image_credential_not_found", "idempotency_conflict", "invalid_request",
  "unconfirmed", "unauthenticated", "generation_unavailable", "outline_not_approved", "approval_stale", "workspace_conflict",
  "inconsistent_references", "invalid_outline", "prompt_budget_exceeded", "batch_active", "batch_closed", "invalid_batch_state",
  "unknown_outcome_pending", "attempt_limit_reached", "page_not_ready", "revision_conflict", "target_locked", "target_unavailable", "not_found",
] as const;
const pageErrors = [
  "image_credential_not_found", "provider_outcome_unknown", "provider_unavailable", "provider_timeout",
  "target_unavailable", "target_changed", "attempt_limit_reached",
  "insufficient_balance", "invalid_api_key", "rate_limit_exceeded", "too_many_jobs",
  "server_draining", "content_policy_violation", "invalid_size", "invalid_quality",
  "image_truncated", "invalid_image", "too_many_images", "images_too_large",
  "prompt_too_long", "invalid_request",
] as const;

const closed = (batch: GenerationBatch) => batch.status === "completed" || batch.status === "abandoned";

function paymentProblem(code: string | undefined, vi: boolean) {
  switch (code) {
    case "insufficient_credits":
      return vi ? "Không đủ credit. Hãy nạp thêm rồi thử lại." : "Insufficient credits. Top up and try again.";
    case "quote_expired": case "quote_required": case "quote_reused": case "quote_mismatch":
      return vi ? "Báo giá không còn hiệu lực. Hãy kiểm tra giá mới trước khi tạo ảnh."
        : "This quote is no longer valid. Review the updated price before generating.";
    case "billing_unavailable": case "pricing_unavailable":
      return vi ? "Tạm thời chưa thể sử dụng credit. Vui lòng thử lại sau." : "Credits are temporarily unavailable. Please try again later.";
  }
}

type Dialog = { kind: "start" } | { kind: "abandon" } | { kind: "apply"; page: BatchPage } | null;

export function GenerationBatchPanel({ projectId, artifactId, userId, capability, approvedOutlineId, workspaceVersion, disabled, onArtifactsChanged, onBusyChange }: {
  projectId: string;
  artifactId: string;
  userId: string;
  capability: BatchCapability;
  approvedOutlineId: string | null;
  workspaceVersion: number;
  /** The planning forms have unsaved or pending changes. */
  disabled: boolean;
  onArtifactsChanged?: () => void;
  onBusyChange?: (busy: boolean) => void;
}) {
  const t = useTranslations("batch");
  const locale = useLocale();
  const labels = imageBillingCopy[locale === "vi" ? "vi" : "en"];
  const billingLabel = (billing?: ImageBilling) => billing?.source === "user"
    ? t("personalSource", { provider: labels.providers[billing.provider] })
    : labels.platform;
  const b = useGenerationBatch({ projectId, artifactId, userId, capability, approvedOutlineId, workspaceVersion, onArtifactsChanged });
  const { batch, approved, busy, error, pendingStart } = b;
  const [dialog, setDialog] = useState<Dialog>(null);
  const opener = useRef<HTMLElement | null>(null);
  const heading = useRef<HTMLHeadingElement>(null);
  const retryFocus = useRef<HTMLButtonElement | null>(null);
  useEffect(() => {
    onBusyChange?.(busy);
    return () => onBusyChange?.(false);
  }, [busy, onBusyChange]);

  useLayoutEffect(() => {
    if (b.loading) return;
    const retry = retryFocus.current;
    retryFocus.current = null;
    if (b.bootstrapError || !retry) return;
    const focused = document.activeElement;
    if (focused === retry || (!retry.isConnected && focused === document.body)) heading.current?.focus();
  }, [b.bootstrapError, b.loading]);

  if (!batch && !approvedOutlineId && !pendingStart && !b.bootstrapError && !b.hasRetried) return null;

  function open(next: Dialog, event: { currentTarget: HTMLElement }) {
    opener.current = event.currentTarget;
    b.clearError();
    setDialog(next);
  }
  async function confirm(action: () => Promise<boolean>) {
    // A failed request keeps the dialog open with its error and the same input.
    if (await action()) setDialog(null);
  }

  const active = batch !== null && !closed(batch);
  const done = batch?.pages.filter(page => page.state === "succeeded").length ?? 0;
  const unknown = batch?.pages.some(page => page.state === "unknown") ?? false;
  const pageCount = approved?.pages.length ?? 0;
  const mode = batch?.providerMode ?? (pendingStart?.imageBilling?.source === "user"
    ? "real" : capability.byokProviders?.length ? null : capability.providerMode);
  const code = knownErrors.find(item => item === error);
  const message = error ? paymentProblem(error, locale === "vi") ?? t(code ? `errors.${code}` : "errors.generic") : null;
  const canStart = b.canStart && !active && !disabled && !busy;
  const stale = batch !== null && batch.approvedOutlineId !== approvedOutlineId;

  return <section className={styles.section} aria-labelledby="batch-heading">
    <header className={styles.header}>
      <div>
        <h3 id="batch-heading" ref={heading} tabIndex={-1}>{t("title")}</h3>
        <p>{t("intro")}</p>
      </div>
      {mode && mode !== "unavailable" && <span className={styles.tag}>{t(`mode.${mode === "real" ? "real" : "mock"}`)}</span>}
    </header>

    {b.bootstrapError === "unauthenticated" && <div className={styles.alert}>
      <p role="alert">{t("errors.unauthenticated")}</p>
      <Button asChild variant="outline" size="sm">
        <Link href={`/login?next=${encodeURIComponent(artifactRoute(projectId, artifactId, "analysis"))}`}>{t("signInAgain")}</Link>
      </Button>
    </div>}
    {b.bootstrapError === "request_failed" && <div className={styles.alert}>
      <p role="alert">{t("bootstrapFailed")}</p>
      <Button type="button" variant="outline" size="sm" aria-disabled={b.loading || busy}
        onBlur={event => { if (event.relatedTarget) retryFocus.current = null; }}
        onClick={event => {
          if (b.loading || busy) return;
          const button = event.currentTarget;
          retryFocus.current = document.activeElement === button ? button : null;
          b.retryBootstrap();
        }}>
        {t("retryBootstrap")}
      </Button>
    </div>}
    {b.loading && <p className={styles.note} role="status">{t("bootstrapLoading")}</p>}

    {message && dialog === null && <div className={styles.alert} role="alert">
      <p>{message}</p>
      {batch && <Button type="button" variant="outline" size="sm" disabled={busy} onClick={() => void b.refresh()}>{t("checkStatus")}</Button>}
    </div>}

    {batch && <>
      <div className={styles.summary}>
        <div>
          <p role="status" aria-live="polite" className={styles.progress}>{t("progress", { done, total: batch.pages.length })}</p>
          <p className={styles.state} data-status={batch.status}>{t(`status.${batch.status}`)}</p>
          {batch.styleId && <p className={styles.note}>{capability.styles?.find(style => style.id === batch.styleId)?.[locale === "vi" ? "vi" : "en"] ?? batch.styleId}</p>}
          {batch.providerMode === "real" && <p className={styles.note}>{t("lockedSource", { source: billingLabel(batch.imageBilling) })}</p>}
          {stale && <p className={styles.note}>{t("staleOutline")}</p>}
          {unknown && active && <p className={styles.note}>{t("unknownHelp")}</p>}
          {b.pollInterrupted && <p className={styles.note}>{t("pollInterrupted")}</p>}
        </div>
        <div className={styles.actions}>
          {batch.status === "running" && <Button type="button" variant="outline" size="sm" disabled={busy} onClick={() => void b.control("pause")}>
            <CirclePause aria-hidden="true" />{t("pause")}</Button>}
          {active && batch.status !== "running" && !unknown && batch.pages.some(page => page.state === "pending") &&
            <Button type="button" variant="outline" size="sm" disabled={busy} onClick={() => void b.control("resume")}>
              <CirclePlay aria-hidden="true" />{t("resume")}</Button>}
          {(active || b.pollInterrupted) && <Button type="button" variant="outline" size="sm" disabled={busy} onClick={() => void b.refresh()}>
            <RefreshCw aria-hidden="true" />{t("checkStatus")}</Button>}
          {active && <Button type="button" variant="ghost" size="sm" disabled={busy} onClick={event => open({ kind: "abandon" }, event)}>
            <Square aria-hidden="true" />{t("abandon")}</Button>}
        </div>
      </div>

      <ol className={styles.pages}>
        {batch.pages.map(page => {
          const failure = pageErrors.find(item => item === page.error?.code);
          return <li key={page.pageId} className={styles.page} data-state={page.state}>
            <div className={styles.preview}>
              {page.assetId
                // Only the authorized asset route is rendered, never a provider URL.
                // eslint-disable-next-line @next/next/no-img-element -- private, authenticated asset
                ? <img src={assetUrl(page.assetId)} alt={t("previewAlt", { title: page.title })} loading="lazy" />
                : <ImagePlus size={26} strokeWidth={1.5} aria-hidden="true" />}
            </div>
            <div className={styles.body}>
              <p className={styles.pageNumber}>{t("pageNumber", { number: page.index + 1 })}</p>
              <h4>{page.title}</h4>
              <p className={styles.pageState}>
                {t(`page.${page.state}`)}
                {page.attempt > 1 && <span> · {t("attempt", { attempt: page.attempt, max: page.maxAttempts })}</span>}
              </p>
              {page.error && <div className={styles.pageErrorBlock}>
                <p className={styles.pageError}>{paymentProblem(page.error.code, locale === "vi") ?? t(failure ? `pageErrors.${failure}` : "pageErrors.generic")}</p>
                {page.error.code === "insufficient_credits" && active && <WalletButton topup />}
              </div>}
            </div>
            <div className={`${styles.actions} ${styles.pageActions}`}>
              {page.state === "failed" && page.error?.code !== "image_credential_not_found" &&
                active && batch.status !== "running" && !unknown && page.attempt < page.maxAttempts &&
                <Button type="button" variant="outline" size="sm" disabled={busy} onClick={() => void b.control("retry_page", page.pageId)}>
                  <RotateCcw aria-hidden="true" />{t("retry")}</Button>}
              {page.state === "succeeded" && (page.application === "applied"
                ? <span className={styles.saved}><Check size={16} aria-hidden="true" />{t("saved")}</span>
                : <Button type="button" size="sm" disabled={busy} onClick={event => open({ kind: "apply", page }, event)}>
                  <Save aria-hidden="true" />{t("apply")}</Button>)}
              <Link className={styles.link} href={artifactRoute(projectId, page.outputArtifactId)}>{t("openArtifact")}</Link>
            </div>
          </li>;
        })}
      </ol>
    </>}

    {!active && !b.loading && (!b.bootstrapError || pendingStart) && <footer className={styles.footer}>
      <p className={styles.note}>
        {pendingStart ? t("pendingStart")
          : !capability.enabled ? t("unavailable")
            : approved ? t("ready", { count: pageCount })
              : t("needsApproval")}
      </p>
      {pendingStart?.imageBilling?.source === "user" &&
        <p className={styles.note}>{t("lockedSource", { source: billingLabel(pendingStart.imageBilling) })}</p>}
      {pendingStart
        ? <Button type="button" disabled={!canStart} onClick={() => void b.start()}>{t("retryStart")}</Button>
        : <Button type="button" disabled={!canStart} onClick={event => open({ kind: "start" }, event)}>
          <ImagePlus aria-hidden="true" />{t(batch ? "startAgain" : "start", { count: pageCount })}</Button>}
    </footer>}

    <Modal open={dialog?.kind === "start"} onOpenChange={next => { if (!next) setDialog(null); }} busy={busy} returnFocusRef={opener}
      title={t("startTitle", { count: pageCount })} description={t("startDescription", { count: pageCount })}>
      {dialog?.kind === "start" && <BatchStartForm key={b.accountScope}
        projectId={projectId} artifactId={artifactId} startInput={b.startInput}
        capability={capability} accountScope={b.accountScope} pending={pendingStart}
        count={pageCount} busy={busy} canStart={canStart} message={message} credentialRejected={error === "image_credential_not_found"}
        clearError={b.clearError} onCancel={() => setDialog(null)}
        onConfirm={(billing, styleId, quoteToken) => void confirm(() => b.start(billing, styleId, quoteToken))} />}
    </Modal>

    <Modal open={dialog?.kind === "abandon"} onOpenChange={next => { if (!next) setDialog(null); }} busy={busy} returnFocusRef={opener}
      title={t("abandonTitle")} description={t("abandonDescription")}>
      {message && <p className={styles.dialogError} role="alert">{message}</p>}
      <div className={styles.dialogActions}>
        <Button type="button" variant="outline" disabled={busy} onClick={() => setDialog(null)}>{t("keepRunning")}</Button>
        <Button type="button" disabled={busy} onClick={() => void confirm(() => b.control("abandon"))}>{t(busy ? "ending" : "abandonConfirm")}</Button>
      </div>
    </Modal>

    <Modal open={dialog?.kind === "apply"} onOpenChange={next => { if (!next) setDialog(null); }} busy={busy} returnFocusRef={opener}
      title={t("applyTitle")} description={t("applyDescription", { title: dialog?.kind === "apply" ? dialog.page.title : "" })}>
      {message && <p className={styles.dialogError} role="alert">{message}</p>}
      <div className={styles.dialogActions}>
        <Button type="button" variant="outline" disabled={busy} onClick={() => setDialog(null)}>{t("cancel")}</Button>
        <Button type="button" disabled={busy} onClick={() => { if (dialog?.kind === "apply") void confirm(() => b.apply(dialog.page.pageId)); }}>
          {t(busy ? "saving" : message ? "applyRetry" : "applyConfirm")}</Button>
      </div>
    </Modal>
  </section>;
}
