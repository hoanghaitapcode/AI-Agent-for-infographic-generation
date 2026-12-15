"use client";

import { useTranslations } from "next-intl";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { ArrowRight, LoaderCircle } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { useToast } from "@/components/ui/toast";
import { REQUEST_TIMEOUT_MS } from "@/lib/constants/generation";
import { getMe, login, register, sendGoogleRecovery, verifyGoogleRecovery } from "../api";
import { authFailure, validateAuth, type AuthMode, type AuthValues, type AuthErrors } from "../validation";
import { PasswordInput } from "./PasswordInput";
import styles from "../auth.module.css";

export function AuthForm({ mode, destination = "/projects", initialError }: { mode: AuthMode; destination?: string; initialError?: string }) {
  const t = useTranslations();
  const router = useRouter();
  const registering = mode === "register";
  const linkingGoogle = !registering && initialError === "account_link_required";
  const [recovering, setRecovering] = useState(false);
  const [codeSent, setCodeSent] = useState(false);
  const [code, setCode] = useState("");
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
    if (!initialError || linkingGoogle) return;
    const errorMap: Record<string, string> = {
      google_not_configured: "auth.errors.googleNotConfigured",
      google_cancelled: "auth.errors.googleCancelled",
      google_state_mismatch: "auth.errors.googleStateMismatch",
      google_invalid_callback: "auth.errors.googleStateMismatch",
      google_exchange_failed: "auth.errors.googleAuthFailed",
      google_auth_failed: "auth.errors.googleAuthFailed",
      google_email_unverified: "auth.errors.googleEmailUnverified",
      account_disabled: "auth.errors.disabled",
      auth_failed: "auth.errors.generic",
    };
    const key = errorMap[initialError] || "auth.errors.generic";
    notify({ id: "oauth-error", kind: "error", message: key });
  }, [initialError, linkingGoogle, notify]);

  useEffect(() => {
    mounted.current = true;
    return () => { mounted.current = false; };
  }, []);

  useEffect(() => {
    if (linkingGoogle) return;
    const controller = new AbortController();
    const timeout = window.setTimeout(() => controller.abort("timeout"), REQUEST_TIMEOUT_MS);
    const check = { active: true };
    sessionCheck.current = check;
    getMe(controller.signal).then(() => {
      if (check.active && !submitting.current && !controller.signal.aborted) router.replace(destination);
    }).catch(() => { /* The form stays usable when logged out or offline. */ })
      .finally(() => window.clearTimeout(timeout));
    return () => { check.active = false; };
  }, [router, destination, linkingGoogle]);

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
    const fields = recovering ? {} : validateAuth(values, mode);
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
      if (recovering && !codeSent) {
        await sendGoogleRecovery(controller.signal);
        if (mounted.current) setCodeSent(true);
        return;
      }
      if (recovering) await verifyGoogleRecovery(code.trim(), controller.signal);
      else if (registering) await register({ ...credentials, displayName: values.displayName.trim() }, controller.signal);
      else await login(linkingGoogle ? { ...credentials, linkGoogle: true } : credentials, controller.signal);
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
      <h1>{registering ? t("auth.registerTitle") : t("auth.loginTitle")}</h1>
      <p className={styles.subtitle}>{registering ? t("auth.registerDescription") : linkingGoogle ? t("auth.linkGoogleDescription") : t("auth.loginDescription")}</p>
      {linkingGoogle && <Button type="button" variant="outline" disabled={pending} onClick={() => {
        setRecovering(!recovering);
        setErrors({});
      }}>{t(recovering ? "auth.recovery.usePassword" : "auth.recovery.useEmail")}</Button>}
      <form ref={form} noValidate onSubmit={submit} aria-busy={pending} className={styles.form}>
        {recovering ? <>
          <p className={styles.hint} role={codeSent ? "status" : undefined}>{t(codeSent ? "auth.recovery.sent" : "auth.recovery.description")}</p>
          {codeSent && <div className={styles.field}>
            <label htmlFor="auth-recovery-code">{t("auth.recovery.code")}</label>
            <Input id="auth-recovery-code" name="code" autoComplete="one-time-code" autoCapitalize="none"
              spellCheck={false} value={code} onChange={event => setCode(event.target.value)} disabled={pending} />
          </div>}
        </> : <>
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
        </>}
        <Button type="submit" size="lg" disabled={pending || (recovering && codeSent && !code.trim())} className={styles.submit}>
          {pending ? <><LoaderCircle className="animate-spin motion-reduce:animate-none" />{registering ? t("auth.creating") : t("auth.loggingIn")}</> : <>
            {recovering ? t(codeSent ? "auth.recovery.verify" : "auth.recovery.send")
              : registering ? t("auth.registerTitle") : linkingGoogle ? t("auth.linkGoogle") : t("common.login")}<ArrowRight />
          </>}
        </Button>
        <span role="status" className="sr-only">{pending ? t("auth.pending") : ""}</span>
      </form>
      <div className={styles.divider}>
        <span>{t("auth.or")}</span>
      </div>
      <Button variant="outline" size="lg" asChild className={styles.googleButton}>
        <a href={`/api/v1/auth/google?dest=${encodeURIComponent(destination)}`}>
          <svg className={styles.googleIcon} viewBox="0 0 24 24" width="18" height="18" aria-hidden="true">
            <path fill="#4285F4" d="M22.56 12.25c0-.78-.07-1.53-.2-2.25H12v4.26h5.92c-.26 1.37-1.04 2.53-2.21 3.31v2.77h3.57c2.08-1.92 3.28-4.74 3.28-8.09z" />
            <path fill="#34A853" d="M12 23c2.97 0 5.46-.98 7.28-2.66l-3.57-2.77c-.98.66-2.23 1.06-3.71 1.06-2.86 0-5.29-1.93-6.16-4.53H2.18v2.84C3.99 20.53 7.7 23 12 23z" />
            <path fill="#FBBC05" d="M5.84 14.09c-.22-.66-.35-1.36-.35-2.09s.13-1.43.35-2.09V7.06H2.18C1.43 8.55 1 10.22 1 12s.43 3.45 1.18 4.94l2.85-2.22.81-.63z" />
            <path fill="#EA4335" d="M12 5.38c1.62 0 3.06.56 4.21 1.64l3.15-3.15C17.45 2.09 14.97 1 12 1 7.7 1 3.99 3.47 2.18 7.06l3.66 2.84c.87-2.6 3.3-4.52 6.16-4.52z" />
          </svg>
          <span>{registering ? t("auth.googleRegister") : t("auth.googleLogin")}</span>
        </a>
      </Button>
      <p className={styles.switch}>{registering ? t("auth.hasAccount") : t("auth.noAccount")} <Link href={switchHref}>{registering ? t("common.login") : t("auth.registerNow")}</Link></p>
    </div>
  );
}
