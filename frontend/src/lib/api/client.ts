import { TransportError, assertSameOriginBase, transport } from "./transport";

/**
 * Typed API error surface shared by domain clients (auth/projects/artifacts).
 * Transport classification is normalized to status + stable code.
 */
export class APIError extends Error {
  constructor(public readonly status: number, public readonly code: string, message: string) {
    super(message);
    this.name = "APIError";
  }
}

function toApiError(error: unknown): APIError {
  if (error instanceof APIError) return error;
  if (error instanceof TransportError) {
    return new APIError(error.status ?? 0, error.code ?? error.kind, error.message);
  }
  if (error instanceof DOMException && (error.name === "AbortError" || error.name === "TimeoutError")) {
    return new APIError(0, error.name === "TimeoutError" ? "timeout" : "cancelled", error.message);
  }
  return new APIError(0, "network", "Không thể kết nối máy chủ.");
}

/**
 * Legacy thin domain adapter over the shared transport. Prefer feature
 * decoders; this keeps existing call sites compiling while they migrate.
 */
export async function apiClient<T>(
  endpoint: string,
  options: RequestInit & { timeoutMs?: number } = {},
): Promise<T> {
  assertSameOriginBase();
  const method = (options.method ?? "GET").toUpperCase() as TransportOptionsMethod;
  const headers = new Headers(options.headers);
  const init: Parameters<typeof transport>[1] = {
    method,
    signal: options.signal ?? undefined,
    cache: options.cache ?? undefined,
    timeoutMs: options.timeoutMs,
    headers,
  };
  if (options.body !== undefined && options.body !== null) {
    if (typeof options.body === "string") init.body = options.body;
    else if (options.body instanceof FormData || options.body instanceof Blob) init.body = options.body;
    else init.body = JSON.parse(String(options.body));
  }
  try {
    return await transport<T>(endpoint, init, ({ body }) => {
      if (body === undefined || body === null) return {} as T;
      return body as T;
    });
  } catch (error) {
    throw toApiError(error);
  }
}

type TransportOptionsMethod = "GET" | "POST" | "PUT" | "PATCH" | "DELETE" | "HEAD";
