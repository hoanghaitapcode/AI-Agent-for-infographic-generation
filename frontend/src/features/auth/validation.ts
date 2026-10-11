import { APIError } from "@/lib/api/client";

export type AuthMode = "login" | "register";
export type AuthValues = { displayName: string; email: string; password: string; confirmPassword: string };
export type AuthErrors = Partial<Record<keyof AuthValues, string>>;

// Go/bcrypt limits are measured in UTF-8 bytes, including Vietnamese names.
const bytes = (value: string) => new TextEncoder().encode(value).length;

export function validateAuth(values: AuthValues, mode: AuthMode): AuthErrors {
  const errors: AuthErrors = {};
  const email = values.email.trim();
  if (mode === "register") {
    if (!values.displayName.trim()) errors.displayName = "Nhập tên hiển thị của bạn.";
    else if (bytes(values.displayName.trim()) > 100) errors.displayName = "Tên hiển thị quá dài. Hãy dùng tên ngắn hơn.";
  }
  if (!email) errors.email = "Nhập địa chỉ email của bạn.";
  else if (bytes(email) > 320 || !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) errors.email = "Địa chỉ email chưa hợp lệ.";
  if (!values.password) errors.password = "Nhập mật khẩu của bạn.";
  else if (mode === "register") {
    if (Array.from(values.password).length < 8) errors.password = "Mật khẩu cần ít nhất 8 ký tự.";
    else if (bytes(values.password) > 72) errors.password = "Mật khẩu quá dài. Hãy dùng mật khẩu ngắn hơn.";
  }
  if (mode === "register") {
    if (!values.confirmPassword) errors.confirmPassword = "Nhập lại mật khẩu để xác nhận.";
    else if (values.password !== values.confirmPassword) errors.confirmPassword = "Mật khẩu xác nhận không khớp.";
  }
  return errors;
}

export function authFailure(error: unknown): { fields?: AuthErrors; message?: string } {
  if (!(error instanceof APIError)) return { message: "Không kết nối được với máy chủ. Kiểm tra mạng rồi thử lại; thông tin bạn nhập vẫn được giữ." };
  if (error.code === "email_exists") return { fields: { email: "Email này đã được sử dụng. Hãy đăng nhập hoặc dùng email khác." } };
  if (error.code === "invalid_credentials") return { message: "Email hoặc mật khẩu không chính xác. Hãy kiểm tra và thử lại." };
  if (error.code === "account_disabled") return { message: "Tài khoản của bạn đã bị vô hiệu hóa. Vui lòng liên hệ người quản trị." };
  if (error.status === 429) return { message: "Bạn đã thử quá nhiều lần. Vui lòng đợi một chút rồi thử lại." };
  if (error.status >= 500) return { message: "Dịch vụ đang tạm thời gián đoạn. Vui lòng thử lại sau; thông tin bạn nhập vẫn được giữ." };
  if (error.status === 400 || error.status === 422) return { message: "Thông tin chưa hợp lệ. Kiểm tra các trường rồi thử lại." };
  return { message: "Chưa thể hoàn tất yêu cầu. Vui lòng thử lại." };
}

export function safeAuthDestination(value?: string): string {
  if (!value || !value.startsWith("/") || value.startsWith("//") || /[\\\x00-\x20]/.test(value)) return "/projects";
  try {
    const url = new URL(value, "https://infocraft.local");
    if (url.origin !== "https://infocraft.local" || /^\/(login|register)(\/|$)/.test(url.pathname)) return "/projects";
    return `${url.pathname}${url.search}${url.hash}`;
  } catch { return "/projects"; }
}
