"use client";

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
        ? { message: "Máy chủ phản hồi chậm. Vui lòng thử lại; thông tin bạn nhập vẫn được giữ." }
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
      <span className={styles.formEyebrow}>{registering ? "BẮT ĐẦU MỘT CÂU CHUYỆN MỚI" : "KHÔNG GIAN SÁNG TẠO CỦA BẠN"}</span>
      <h1>{registering ? "Tạo tài khoản" : "Chào mừng trở lại."}</h1>
      <p className={styles.subtitle}>{registering ? "Một bước nhỏ để bắt đầu cùng InfoCraft." : "Đăng nhập để tiếp tục câu chuyện của bạn."}</p>
      <form ref={form} noValidate onSubmit={submit} aria-busy={pending} className={styles.form}>
        {error && <div ref={alert} role="alert" tabIndex={-1} className={styles.errorAlert}><CircleAlert size={18} /><p>{error}</p></div>}
        {registering && <div className={styles.field}>
          <label htmlFor="auth-displayName">Tên hiển thị</label>
          <Input {...fieldProps("displayName")} autoComplete="nickname" placeholder="Tên bạn muốn mọi người biết đến" />
          {errors.displayName && <p id="auth-displayName-error" className={styles.fieldError}>{errors.displayName}</p>}
        </div>}
        <div className={styles.field}>
          <label htmlFor="auth-email">Email</label>
          <Input {...fieldProps("email")} type="email" autoComplete="email" inputMode="email" autoCapitalize="none" spellCheck={false} placeholder="ban@example.com" />
          {errors.email && <p id="auth-email-error" className={styles.fieldError}>{errors.email}</p>}
        </div>
        <div className={styles.field}>
          <label htmlFor="auth-password">Mật khẩu</label>
          <PasswordInput {...fieldProps("password")} label="Mật khẩu" autoComplete={registering ? "new-password" : "current-password"} placeholder={registering ? "Tạo mật khẩu của bạn" : "Nhập mật khẩu của bạn"} />
          {registering && <p id="password-hint" className={styles.hint}>Ít nhất 8 ký tự. Bạn có thể dùng chữ, số và ký hiệu.</p>}
          {errors.password && <p id="auth-password-error" className={styles.fieldError}>{errors.password}</p>}
        </div>
        {registering && <div className={styles.field}>
          <label htmlFor="auth-confirmPassword">Xác nhận mật khẩu</label>
          <PasswordInput {...fieldProps("confirmPassword")} label="Mật khẩu xác nhận" autoComplete="new-password" placeholder="Nhập lại mật khẩu" />
          {errors.confirmPassword && <p id="auth-confirmPassword-error" className={styles.fieldError}>{errors.confirmPassword}</p>}
        </div>}
        <Button type="submit" size="lg" disabled={pending} className={styles.submit}>
          {pending ? <><LoaderCircle className="animate-spin motion-reduce:animate-none" />{registering ? "Đang tạo tài khoản…" : "Đang đăng nhập…"}</> : <>{registering ? "Tạo tài khoản" : "Đăng nhập"}<ArrowRight /></>}
        </Button>
        <span role="status" className="sr-only">{pending ? "Đang xử lý yêu cầu. Vui lòng đợi." : ""}</span>
      </form>
      <p className={styles.switch}>{registering ? "Đã có tài khoản?" : "Chưa có tài khoản?"} <Link href={switchHref}>{registering ? "Đăng nhập" : "Đăng ký ngay"}</Link></p>
      <div className={styles.formFooter}><LockKeyhole size={14} /><span>{registering ? "Tạo tài khoản để truy cập không gian dự án của bạn." : "Không gian riêng cho những ý tưởng của bạn."}</span></div>
      <Link className={styles.demoLink} href="/editor-demo">Bạn muốn khám phá trước? Xem demo <ArrowRight size={13} /></Link>
    </div>
  );
}
