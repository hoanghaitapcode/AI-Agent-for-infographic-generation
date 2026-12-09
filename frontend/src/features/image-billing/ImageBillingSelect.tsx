"use client";

import { useId } from "react";
import { imageBillingCopy, type ImageBillingLabels } from "./copy";
import {
  imageProviders,
  resolveImageBilling,
  selectImageBillingSource,
  type ImageBillingSelection,
  type ImageBillingSource,
  type ImageCredentialsState,
  type ImageProvider,
} from "./model";
import styles from "./image-billing.module.css";

export type ImageBillingSelectProps = {
  value: ImageBillingSelection;
  onChange: (value: ImageBillingSelection) => void;
  credentials: ImageCredentialsState;
  platformAvailable: boolean;
  disabled?: boolean;
  /** Localized, user-safe job error. Do not pass provider response bodies. */
  error?: string;
  onManageCredentials: (provider: ImageProvider) => void;
  onRetryCredentials?: () => void;
  labels?: ImageBillingLabels;
};

/** Place beside Generate. The parent retains the prompt and owns job submission. */
export function ImageBillingSelect({
  value,
  onChange,
  credentials,
  platformAvailable,
  disabled,
  error,
  onManageCredentials,
  onRetryCredentials,
  labels = imageBillingCopy.vi,
}: ImageBillingSelectProps) {
  const id = useId();
  const source = value.source === "platform" ? "platform" : value.provider;
  const resolution = resolveImageBilling(value, credentials, platformAvailable);
  const activeCredentials = credentials.status === "ready"
    ? credentials.credentials.filter(key => key.provider === source && key.status === "active")
    : [];
  const selectedKey = value.source === "user"
    ? activeCredentials.find(key => key.id === value.credentialId)
    : undefined;
  const showUnavailableKey = credentials.status === "ready" && resolution.issue === "unavailableCredential";
  const describedBy = `${id}-billing-note${error ? ` ${id}-billing-error` : ""}`;
  const personalSource = source === "platform" ? null : source;
  const belongsToKey = value.source === "user" && error !== undefined;

  return (
    <fieldset aria-label={labels.source} className={styles.group} disabled={disabled}>
      <div className={styles.field}>
        <label className={styles.label} htmlFor={`${id}-source`}>{labels.source}</label>
        <select
          className={styles.control}
          id={`${id}-source`}
          value={source}
          aria-describedby={describedBy}
          aria-invalid={value.source === "platform" && Boolean(error || resolution.issue) || undefined}
          onChange={event => onChange(selectImageBillingSource(event.currentTarget.value as ImageBillingSource))}
        >
          <option value="platform" disabled={!platformAvailable}>{labels.platform}</option>
          {imageProviders.map(provider => (
            <option key={provider} value={provider}>{labels.providers[provider]}</option>
          ))}
        </select>
      </div>
      {personalSource && (
        <div className={styles.field}>
          <label className={styles.label} htmlFor={`${id}-credential`}>{labels.credential}</label>
          <select
            className={styles.control}
            id={`${id}-credential`}
            value={selectedKey?.id ?? ""}
            disabled={activeCredentials.length === 0}
            aria-describedby={describedBy}
            aria-invalid={belongsToKey || showUnavailableKey || undefined}
            onChange={event => onChange({
              source: "user",
              provider: personalSource,
              credentialId: event.currentTarget.value || null,
            })}
          >
            <option value="">{showUnavailableKey ? labels.unavailableSelection : labels.selectCredential}</option>
            {activeCredentials.map(key => <option key={key.id} value={key.id}>{key.label}</option>)}
          </select>
        </div>
      )}
      <p className={styles.summary} id={`${id}-billing-note`} role="status">
        {resolution.issue ? labels.issues[resolution.issue]
          : selectedKey && personalSource ? labels.personalBilling(labels.providers[personalSource], selectedKey.label)
          : labels.platformBilling}
      </p>
      {error && <p className={styles.error} id={`${id}-billing-error`} role="alert">{error}</p>}
      {personalSource && (
        <div className={styles.actions}>
          <button className={styles.action} type="button" onClick={() => onManageCredentials(personalSource)}>
            {credentials.status === "ready" && activeCredentials.length === 0
              ? labels.addCredential : labels.manageCredentials}
          </button>
          {credentials.status === "error" && onRetryCredentials && (
            <button className={styles.action} type="button" onClick={onRetryCredentials}>{labels.retry}</button>
          )}
        </div>
      )}
    </fieldset>
  );
}
