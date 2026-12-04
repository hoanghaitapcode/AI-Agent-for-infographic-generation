"use client";

import { useId, useRef, useState, type FormEvent } from "react";
import { imageBillingCopy, type ImageBillingLabels } from "./copy";
import {
  imageProviders,
  type ImageCredentialsState,
  type ImageProvider,
  type NewImageCredential,
} from "./model";
import styles from "./image-billing.module.css";

export type ImageCredentialsPanelProps = {
  /** A stable account/session boundary. Change it on sign-out or account switch. */
  accountScopeKey: string;
  state: ImageCredentialsState;
  initialProvider?: ImageProvider;
  /** Resolve after updating owner-scoped metadata; reject on error. */
  onAdd: (input: NewImageCredential) => Promise<void>;
  /** Resolve after updating owner-scoped metadata; reject on error. */
  onRevoke: (id: string) => Promise<void>;
  onRetry?: () => void;
  labels?: ImageBillingLabels;
};

type Notice = "adding" | "added" | "addFailed" | "revoking" | "revokedNotice" | "revokeFailed";

export function ImageCredentialsPanel(props: ImageCredentialsPanelProps) {
  return <ScopedCredentialsPanel key={props.accountScopeKey} {...props} />;
}

/** A standalone form: render outside the form that submits generation jobs. */
function ScopedCredentialsPanel({
  state,
  initialProvider = "openai",
  onAdd,
  onRevoke,
  onRetry,
  labels = imageBillingCopy.vi,
}: ImageCredentialsPanelProps) {
  const id = useId();
  const [provider, setProvider] = useState<ImageProvider>(initialProvider);
  const [label, setLabel] = useState("");
  const [confirmId, setConfirmId] = useState<string | null>(null);
  const [notice, setNotice] = useState<Notice | null>(null);
  const apiKeyRef = useRef<HTMLInputElement>(null);
  const headingRef = useRef<HTMLHeadingElement>(null);
  const revokeTrigger = useRef<HTMLButtonElement | null>(null);
  const actionPending = useRef(false);
  const pending = notice === "adding" || notice === "revoking";
  const failed = notice === "addFailed" || notice === "revokeFailed";

  async function add(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const input = apiKeyRef.current;
    const trimmedLabel = label.trim();
    if (actionPending.current || !input || !trimmedLabel || !input.value.trim()) return;

    actionPending.current = true;
    setNotice("adding");
    // Keep the raw key out of component state and clear the input even on failure.
    const request = { provider, label: trimmedLabel, apiKey: input.value.trim() };
    input.value = "";

    try {
      await onAdd(request);
      setLabel("");
      setNotice("added");
    } catch {
      setNotice("addFailed");
    } finally {
      actionPending.current = false;
    }
  }

  async function revoke(credentialId: string) {
    if (actionPending.current) return;
    actionPending.current = true;
    setNotice("revoking");
    try {
      await onRevoke(credentialId);
      setConfirmId(null);
      setNotice("revokedNotice");
      headingRef.current?.focus();
    } catch {
      setNotice("revokeFailed");
    } finally {
      actionPending.current = false;
    }
  }

  return (
    <section className={styles.group} aria-labelledby={`${id}-heading`}>
      <h2 ref={headingRef} id={`${id}-heading`} tabIndex={-1}>{labels.heading}</h2>
      {state.status === "loading" && <p className={styles.summary} role="status">{labels.issues.credentialsLoading}</p>}
      {state.status === "error" && (
        <div className={styles.group}>
          <p className={styles.error} role="alert">{labels.issues.credentialsUnavailable}</p>
          {onRetry && <button className={styles.action} type="button" onClick={onRetry}>{labels.retry}</button>}
        </div>
      )}
      {state.status === "ready" && (state.credentials.length === 0
        ? <p className={styles.summary}>{labels.noKeys}</p>
        : <ul className={styles.list} aria-label={labels.heading}>
          {state.credentials.map(key => (
            <li key={key.id} className={styles.item}>
              <strong>{key.label}</strong>
              <p className={styles.metadata}>
                {labels.providers[key.provider]} · {key.status === "active" ? labels.active : labels.revoked}
              </p>
              {key.status === "active" && <>
                <button
                  className={styles.action}
                  type="button"
                  disabled={pending}
                  aria-expanded={confirmId === key.id}
                  onClick={event => {
                    revokeTrigger.current = event.currentTarget;
                    setConfirmId(confirmId === key.id ? null : key.id);
                    setNotice(null);
                  }}
                >{labels.revokeAction(key.label)}</button>
                {confirmId === key.id && <>
                  <p id={`${id}-confirm-revoke`}>{labels.revokeConfirm(key.label)}</p>
                  <div className={styles.actions}>
                    <button className={styles.action} type="button" disabled={pending}
                      aria-describedby={`${id}-confirm-revoke`} onClick={() => void revoke(key.id)}>
                      {labels.confirm}
                    </button>
                    <button className={styles.action} type="button" disabled={pending} onClick={() => {
                      revokeTrigger.current?.focus();
                      setConfirmId(null);
                      setNotice(null);
                    }}>{labels.cancel}</button>
                  </div>
                </>}
              </>}
            </li>
          ))}
        </ul>
      )}
      <form onSubmit={add} aria-label={labels.addCredential}>
        <fieldset className={styles.group} disabled={pending}>
          <legend className={styles.label}>{labels.addCredential}</legend>
          <div className={styles.field}>
            <label htmlFor={`${id}-provider`}>{labels.provider}</label>
            <select
              className={styles.control}
              id={`${id}-provider`}
              value={provider}
              onChange={event => setProvider(event.currentTarget.value as ImageProvider)}
            >
              {imageProviders.map(value => <option key={value} value={value}>{labels.providers[value]}</option>)}
            </select>
          </div>
          <div className={styles.field}>
            <label htmlFor={`${id}-label`}>{labels.keyLabel}</label>
            <input
              className={styles.control}
              id={`${id}-label`}
              value={label}
              onChange={event => setLabel(event.currentTarget.value)}
              pattern=".*\S.*"
              required
            />
          </div>
          <div className={styles.field}>
            <label htmlFor={`${id}-api-key`}>{labels.apiKey}</label>
            <input
              ref={apiKeyRef}
              className={styles.control}
              id={`${id}-api-key`}
              type="password"
              autoComplete="off"
              autoCapitalize="none"
              spellCheck={false}
              pattern=".*\S.*"
              aria-invalid={notice === "addFailed" || undefined}
              aria-describedby={`${id}-key-help${notice === "addFailed" ? ` ${id}-notice` : ""}`}
              required
            />
            <p className={styles.summary} id={`${id}-key-help`}>{labels.keyHelp}</p>
          </div>
          <button className={styles.action} type="submit">{labels.addAction}</button>
        </fieldset>
      </form>
      {notice && (
        <p className={failed ? styles.error : styles.status} id={`${id}-notice`} role={failed ? "alert" : "status"}>
          {labels[notice]}
        </p>
      )}
    </section>
  );
}
