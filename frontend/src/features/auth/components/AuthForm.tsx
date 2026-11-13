"use client";

import { useTranslations } from "next-intl";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { ArrowRight, LoaderCircle, LockKeyhole } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { useToast } from "@/components/ui/toast";
import { REQUEST_TIMEOUT_MS } from "@/lib/constants/generation";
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
  const notify = useToast();
  const [pending, setPending] = useState(false);
  const submitting = useRef(false);
  const mounted = useRef(false);
  const sessionCheck = useRef<{ active: boolean } | null>(null);
  const form = useRef<HTMLFormElement>(null);
  const switchRoute = registering ? "/login" : "/register";
  const switchHref = destination === "/projects" ? switchRoute : `${switchRoute}?next=${encodeURIComponent(destination)}`;

  useEffect(() => {
    mounted.current = true;
    return () => { mounted.current = false; };
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    const timeout = window.setTimeout(() => controller.abort("timeout"), REQUEST_TIMEOUT_MS);
    const check = { active: true };
    sessionCheck.current = check;
    getMe(controller.signal).then(() => {
      if (check.active && !submitting.current && !controller.signal.aborted) router.replace(destination);
    }).catch(() => { /* The form stays usable when logged out or offline. */ })
      .finally(() => window.clearTimeout(timeout));
    return () => { check.active = false; };
  }, [router, destination]);

  const change = (field: keyof AuthValues, value: string) => {
    setValues(current => ({ ...current, [field]: value }));
    setErrors(current => ({ ...current, [field]: undefined, ...(field === "password" ? { confirmPassword: undefined } : {}) }));
  };
  // Fields are disabled while a request is pending and a disabled field cannot
  // take focus, so the first invalid field is focused only after the render
  // that shows the errors with the fields enabled again.
  const focusRequest = useRef<AuthErrors | null>(null);
  useEffect(() => {
    const fields = focusRequest.current;
    if (pending || !fields) return;
    focusRequest.current = null;
    const first = Object.keys(fields)[0];
    const input = first && form.current?.elements.namedItem(first);
    if (input instanceof HTMLElement) input.focus();
  }, [pending, errors]);
  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (submitting.current) return;
    const fields = validateAuth(values, mode);
    if (Object.keys(fields).length) focusRequest.current = fields;
    setErrors(fields);
    if (Object.keys(fields).length) return;
    submitting.current = true;
    if (sessionCheck.current) sessionCheck.current.active = false;
    const controller = new AbortController();
    const timeout = window.setTimeout(() => controller.abort("timeout"), REQUEST_TIMEOUT_MS);
    setPending(true);
    try {
      const credentials = { email: values.email.trim().toLowerCase(), password: values.password };
      if (registering) await register({ ...credentials, displayName: values.displayName.trim() }, controller.signal);
      else await login(credentials, controller.signal);
      if (!mounted.current) return;
      controller.signal.throwIfAborted();
      notify({ id: "auth", kind: "success", message: registering ? "notifications.registered" : "notifications.loggedIn" });
      router.replace(destination);
    } catch (cause) {
      if (!mounted.current) return;
      const failure = controller.signal.reason === "timeout"
        ? { message: "auth.errors.timeout" }
        : authFailure(cause);
      if (failure.fields) focusRequest.current = failure.fields;
      setErrors(failure.fields ?? {});
      if (failure.message) notify({ id: "auth", kind: "error", message: failure.message });
    } finally {
      window.clearTimeout(timeout);
      if (mounted.current) setPending(false);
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
