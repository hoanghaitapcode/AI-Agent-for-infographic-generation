"use client";

import { useTranslations } from "next-intl";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { ArrowRight, CircleAlert, LoaderCircle, LockKeyhole } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { getMe, login, register } from "../api";
import { authFailure, validateAuth, type AuthMode, type AuthValues, type AuthErrors } from "../validation";
import { PasswordInput } from "./PasswordInput";
import styles from "../auth.module.css";

export function AuthForm({ mode, destination = "/projects" }: { mode: AuthMode; destination?: string }) {
  const t = useTranslations();
  const router = useRouter();
  const registering = mode === "register";
  const [values, setValues] = useState<AuthValues>({ displayName: "", email: "", password: "", confirmPassword: "" });
  const [errors, setErrors] = useState<AuthErrors>({});
  const [error, setError] = useState("");
  const [pending, setPending] = useState(false);
  const submitting = useRef(false);
  const request = useRef<AbortController | null>(null);
  const sessionCheck = useRef<AbortController | null>(null);
  const form = useRef<HTMLFormElement>(null);
  const alert = useRef<HTMLDivElement>(null);
  const switchRoute = registering ? "/login" : "/register";
  const switchHref = destination === "/projects" ? switchRoute : `${switchRoute}?next=${encodeURIComponent(destination)}`;

  useEffect(() => {
    const controller = new AbortController();
    sessionCheck.current = controller;
    getMe(controller.signal).then(() => {
      if (!controller.signal.aborted) router.replace(destination);
    }).catch(() => { /* The form stays usable when logged out or offline. */ });
    return () => { controller.abort(); request.current?.abort(); };
  }, [router, destination]);

  useEffect(() => {
    if (error) alert.current?.focus();
  }, [error]);

  const change = (field: keyof AuthValues, value: string) => {
    setValues(current => ({ ...current, [field]: value }));
    setErrors(current => ({ ...current, [field]: undefined, ...(field === "password" ? { confirmPassword: undefined } : {}) }));
    setError("");
  };
  const focusError = (fields: AuthErrors) => {
    const first = Object.keys(fields)[0];
    const input = first && form.current?.elements.namedItem(first);
    if (input instanceof HTMLElement) input.focus();
  };
  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (submitting.current) return;
    const fields = validateAuth(values, mode);
    setErrors(fields);
    setError("");
    if (Object.keys(fields).length) { requestAnimationFrame(() => focusError(fields)); return; }
    submitting.current = true;
    sessionCheck.current?.abort();
    const controller = new AbortController();
    request.current = controller;
    const timeout = window.setTimeout(() => controller.abort("timeout"), 15000);
    setPending(true);
    try {
      const credentials = { email: values.email.trim().toLowerCase(), password: values.password };
      if (registering) await register({ ...credentials, displayName: values.displayName.trim() }, controller.signal);
      else await login(credentials, controller.signal);
      if (!controller.signal.aborted) router.replace(destination);
    } catch (cause) {
      if (controller.signal.aborted && controller.signal.reason !== "timeout") return;
      const failure = controller.signal.reason === "timeout"
        ? { message: "auth.errors.timeout" }
        : authFailure(cause);
      setErrors(failure.fields ?? {});
      setError(failure.message ?? "");
      if (failure.fields) requestAnimationFrame(() => focusError(failure.fields!));
    } finally {
      window.clearTimeout(timeout);
      if (!controller.signal.aborted || controller.signal.reason === "timeout") setPending(false);
      submitting.current = false;
    }
  };
  const fieldProps = (field: keyof AuthValues) => ({
    id: `auth-${field}`, name: field, required: true, disabled: pending,
    value: values[field], onChange: (event: React.ChangeEvent<HTMLInputElement>) => change(field, event.target.value),
    "aria-invalid": !!errors[field],
    "aria-describedby": [errors[field] && `auth-${field}-error`, registering && field === "password" && "password-hint"].filter(Boolean).join(" ") || undefined,
  });

  return (
    <div className={styles.formCard}>
      <span className={styles.formEyebrow}>{registering ? t("auth.registerEyebrow") : t("auth.loginEyebrow")}</span>
      <h1>{registering ? t("auth.registerTitle") : t("auth.loginTitle")}</h1>
      <p className={styles.subtitle}>{registering ? t("auth.registerDescription") : t("auth.loginDescription")}</p>
      <form ref={form} noValidate onSubmit={submit} aria-busy={pending} className={styles.form}>
        {error && <div ref={alert} role="alert" tabIndex={-1} className={styles.errorAlert}><CircleAlert size={18} /><p>{t(error)}</p></div>}
        {registering && <div className={styles.field}>
          <label htmlFor="auth-displayName">{t("auth.displayName")}</label>
          <Input {...fieldProps("displayName")} autoComplete="nickname" placeholder={t("auth.namePlaceholder")} />
          {errors.displayName && <p id="auth-displayName-error" className={styles.fieldError}>{t(errors.displayName)}</p>}
        </div>}
        <div className={styles.field}>
          <label htmlFor="auth-email">{t("auth.email")}</label>
          <Input {...fieldProps("email")} type="email" autoComplete="email" inputMode="email" autoCapitalize="none" spellCheck={false} placeholder={t("auth.emailPlaceholder")} />
          {errors.email && <p id="auth-email-error" className={styles.fieldError}>{t(errors.email)}</p>}
        </div>
        <div className={styles.field}>
          <label htmlFor="auth-password">{t("auth.password")}</label>
          <PasswordInput {...fieldProps("password")} label={t("auth.password")} autoComplete={registering ? "new-password" : "current-password"} placeholder={registering ? t("auth.newPassword") : t("auth.enterPassword")} />
          {registering && <p id="password-hint" className={styles.hint}>{t("auth.passwordHint")}</p>}
          {errors.password && <p id="auth-password-error" className={styles.fieldError}>{t(errors.password)}</p>}
        </div>
        {registering && <div className={styles.field}>
          <label htmlFor="auth-confirmPassword">{t("auth.confirmPassword")}</label>
          <PasswordInput {...fieldProps("confirmPassword")} label={t("auth.confirmPasswordLabel")} autoComplete="new-password" placeholder={t("auth.repeatPassword")} />
          {errors.confirmPassword && <p id="auth-confirmPassword-error" className={styles.fieldError}>{t(errors.confirmPassword)}</p>}
        </div>}
        <Button type="submit" size="lg" disabled={pending} className={styles.submit}>
          {pending ? <><LoaderCircle className="animate-spin motion-reduce:animate-none" />{registering ? t("auth.creating") : t("auth.loggingIn")}</> : <>{registering ? t("auth.registerTitle") : t("common.login")}<ArrowRight /></>}
        </Button>
        <span role="status" className="sr-only">{pending ? t("auth.pending") : ""}</span>
      </form>
      <p className={styles.switch}>{registering ? t("auth.hasAccount") : t("auth.noAccount")} <Link href={switchHref}>{registering ? t("common.login") : t("auth.registerNow")}</Link></p>
      <div className={styles.formFooter}><LockKeyhole size={14} /><span>{registering ? t("auth.registerFooter") : t("auth.loginFooter")}</span></div>
      <Link className={styles.demoLink} href="/editor-demo">{t("auth.tryFirst")} <ArrowRight size={13} /></Link>
    </div>
  );
}
