/**
 * API Client sử dụng native fetch
 * Gói gọn logic gọi backend và mặc định gửi kèm cookie (credentials: 'include')
 */

const API_BASE = process.env.NEXT_PUBLIC_API_URL ?? "";

export class APIError extends Error {
  constructor(public readonly status: number, public readonly code: string, message: string) {
    super(message);
    this.name = "APIError";
  }
}

export async function apiClient<T>(
  endpoint: string,
  options: RequestInit = {}
): Promise<T> {
  const url = `${API_BASE}${endpoint}`;

  const headers = new Headers(options.headers);
  if (!headers.has("Content-Type") && !(options.body instanceof FormData)) {
    headers.set("Content-Type", "application/json");
  }

  const response = await fetch(url, {
    ...options,
    headers,
    // Bắt buộc gửi cookie lên backend (quan trọng cho session auth)
    credentials: "include",
  });

  if (!response.ok) {
    let errorMsg = response.statusText || "API Error";
    let errorCode = "unknown_error";
    try {
      const errorData = await response.json();
      errorMsg = errorData.error?.message || errorData.message || errorMsg;
      errorCode = errorData.error?.code || errorCode;
    } catch {
      // Non-JSON responses still retain their HTTP status.
    }
    throw new APIError(response.status, errorCode, errorMsg);
  }

  // Handle empty responses
  if (response.status === 204) {
    return {} as T;
  }

  return response.json();
}
