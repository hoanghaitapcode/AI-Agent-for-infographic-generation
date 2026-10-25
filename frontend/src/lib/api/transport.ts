/**
 * Shared browser HTTP transport (R13).
 *
 * Policy: same-origin relative /api/* only. Cookie, Content-Type, timeout vs
 * cancel, and typed error classification live here — not in feature clients.
 * Feature decoders map domain errors on top; this module never auto-retries.
 */

export type TransportKind = "timeout" | "cancelled" | "network" | "http" | "invalid_response";

export class TransportError extends Error {
  readonly kind: TransportKind;
  readonly status?: number;
  readonly code?: string;
  readonly currentRevision?: number;
  readonly httpMessage?: string;

  constructor(
    kind: TransportKind,
    message: string,
    options: { status?: number; code?: string; currentRevision?: number; httpMessage?: string; cause?: unknown } = {},
  ) {
    super(message, options.cause !== undefined ? { cause: options.cause } : undefined);
    this.name = "TransportError";
    this.kind = kind;
    this.status = options.status;
    this.code = options.code;
    this.currentRevision = options.currentRevision;
    this.httpMessage = options.httpMessage;
  }
}

export type HttpMethod = "GET" | "POST" | "PUT" | "PATCH" | "DELETE" | "HEAD";

export type JsonObject = Record<string, unknown>;

export type TransportBody = unknown | undefined;

export type TransportOptions = {
  method?: HttpMethod;
  /** Plain objects are JSON-encoded; FormData/Blob/string/URLSearchParams pass through. */
  body?: TransportBody;
  signal?: AbortSignal;
  timeoutMs?: number;
  headers?: HeadersInit;
  cache?: RequestCache;
};

export type TransportResult<T> = {
  status: number;
  body: T;
  headers: Headers;
};

export type DecodeFn<T> = (result: TransportResult<unknown>) => T;

export type TransportRequest = <T>(
  path: string,
  options: TransportOptions,
  decode: DecodeFn<T>,
) => Promise<T>;

export type TransportFetch = (input: RequestInfo | URL, init?: RequestInit) => Promise<Response>;

export type TransportClock = {
  now: () => number;
  setTimeout: (handler: () => void, ms: number) => unknown;
  clearTimeout: (handle: unknown) => void;
};

export type TransportConfig = {
  fetchImpl?: TransportFetch;
  clock?: TransportClock;
  /** Optional CSRF token for cookie-based mutations (auth contract hook). */
  csrfToken?: () => string | undefined;
};

const MUTATION_METHODS = new Set<HttpMethod>(["POST", "PUT", "PATCH", "DELETE"]);
const defaultClock: TransportClock = {
  now: () => Date.now(),
  setTimeout: (handler, ms) => setTimeout(handler, ms),
  clearTimeout: (handle) => clearTimeout(handle as ReturnType<typeof setTimeout>),
};

export function assertSameOriginBase(): void {
  const legacy = process.env.NEXT_PUBLIC_API_URL;
  if (legacy && legacy.trim()) {
    throw new Error(
      "NEXT_PUBLIC_API_URL must not be set. Browser clients use same-origin /api/* and the Next rewrite proxies to API_INTERNAL_URL. " +
        "Remove the public env var and set API_INTERNAL_URL on the server/build deployment instead.",
    );
  }
}

function isPlainJsonObject(body: unknown): body is JsonObject {
  return typeof body === "object" && body !== null && !(body instanceof FormData) &&
    !(body instanceof Blob) && !(body instanceof ArrayBuffer) && !(body instanceof URLSearchParams) &&
    !(body instanceof ReadableStream) && !Array.isArray(body);
}

function encodeBody(body: TransportBody, headers: Headers): BodyInit | undefined {
  if (body === undefined) return undefined;
  if (typeof body === "string") return body;
  if (isPlainJsonObject(body) || Array.isArray(body)) {
    if (!headers.has("Content-Type")) headers.set("Content-Type", "application/json");
    return JSON.stringify(body);
  }
  return body as BodyInit;
}

export function isTransportError(value: unknown): value is TransportError {
  return value instanceof TransportError;
}

function readErrorEnvelope(body: unknown): { message?: string; code?: string; currentRevision?: number } {
  if (typeof body !== "object" || body === null || Array.isArray(body)) return {};
  const root = body as JsonObject;
  const envelope = (typeof root.error === "object" && root.error !== null && !Array.isArray(root.error)
    ? root.error as JsonObject
    : root);
  const message = typeof envelope.message === "string" && envelope.message ? envelope.message
    : typeof root.message === "string" && root.message ? root.message : undefined;
  const code = typeof envelope.code === "string" && envelope.code ? envelope.code : undefined;
  const currentRevision = typeof envelope.currentRevision === "number" && Number.isInteger(envelope.currentRevision)
    ? envelope.currentRevision : undefined;
  return { message, code, currentRevision };
}

function safeHttpMessage(status: number, statusText: string, envelopeMessage?: string) {
  if (envelopeMessage && envelopeMessage.length <= 400) return envelopeMessage;
  return statusText || `Request failed with status ${status}.`;
}

function responseHeaders(response: Response): Headers {
  return response.headers ?? new Headers();
}

async function readJsonBody(response: Response): Promise<unknown> {
  const contentType = responseHeaders(response).get("Content-Type") ?? "";
  if (contentType && !contentType.includes("application/json")) return null;
  try {
    return await response.json();
  } catch {
    return null;
  }
}

export function createTransport(config: TransportConfig = {}): TransportRequest {
  assertSameOriginBase();
  const clock = config.clock ?? defaultClock;
  const csrfToken = config.csrfToken;
  const baseFetch: TransportFetch = config.fetchImpl ?? ((input, init) => fetch(input, init));

  return async function request<T>(
    path: string,
    options: TransportOptions = {},
    decode: DecodeFn<T>,
  ): Promise<T> {
    const method = (options.method ?? "GET").toUpperCase() as HttpMethod;
    const headers = new Headers(options.headers);
    const token = csrfToken?.();
    if (token && MUTATION_METHODS.has(method)) headers.set("X-CSRF-Token", token);
    const body = encodeBody(options.body, headers);

    const controller = new AbortController();
    let timedOut = false;
    const timer = options.timeoutMs
      ? clock.setTimeout(() => {
          timedOut = true;
          controller.abort("timeout");
        }, options.timeoutMs)
      : undefined;

    const onCallerAbort = () => controller.abort(options.signal?.reason ?? "cancelled");
    if (options.signal) {
      if (options.signal.aborted) onCallerAbort();
      else options.signal.addEventListener("abort", onCallerAbort, { once: true });
    }

    let response: Response;
    try {
      controller.signal.throwIfAborted();
      response = await baseFetch(path, {
        method,
        headers,
        body,
        credentials: "same-origin",
        cache: options.cache ?? "no-store",
        signal: controller.signal,
      });
    } catch (cause) {
      const reason = controller.signal.reason;
      if (timedOut) throw new TransportError("timeout", "Request deadline exceeded.", { cause });
      if (options.signal?.aborted) {
        throw new TransportError("cancelled", "Request cancelled by caller.", { cause, code: String(reason ?? "cancelled") });
      }
      if (reason === "timeout") throw new TransportError("timeout", "Request deadline exceeded.", { cause });
      if (reason === "cancelled" || reason === "scope_changed" || reason === "session_changed") {
        throw new TransportError("cancelled", "Request cancelled.", { cause, code: String(reason) });
      }
      throw new TransportError("network", "Network error while calling the API.", { cause });
    } finally {
      if (timer !== undefined) clock.clearTimeout(timer);
      options.signal?.removeEventListener("abort", onCallerAbort);
    }

    if (!response.ok) {
      const raw = await readJsonBody(response);
      const envelope = readErrorEnvelope(raw);
      throw new TransportError("http", safeHttpMessage(response.status, response.statusText, envelope.message), {
        status: response.status,
        code: envelope.code,
        currentRevision: envelope.currentRevision,
        httpMessage: envelope.message,
      });
    }

    if (response.status === 204) return decode({ status: response.status, body: undefined, headers: responseHeaders(response) });
    const raw = await readJsonBody(response);
    try {
      return decode({ status: response.status, body: raw, headers: responseHeaders(response) });
    } catch (cause) {
      if (isTransportError(cause)) throw cause;
      throw new TransportError("invalid_response", "API returned an unexpected payload.", {
        status: response.status,
        cause,
      });
    }
  };
}

/** Default browser transport: same-origin cookies, optional CSRF. */
export const transport: TransportRequest = createTransport({
  csrfToken: () => (typeof document !== "undefined" ? document.cookie.match(/(?:^|;\s*)csrf_token=([^;]+)/)?.[1] : undefined),
});

/**
 * Fetch-level authenticated client for domain clients that still inject
 * `typeof fetch` (document/image/edits/artifact-scoped adapters).
 * Applies the same cookie/CSRF/header policy as `request`.
 */
export function createAuthenticatedFetch(
  request: TransportFetch = (...args) => fetch(...args),
  csrfToken?: () => string | undefined,
): typeof fetch {
  return (input, init = {}) => {
    const headers = new Headers(init.headers);
    const method = (init.method ?? "GET").toUpperCase();
    const token = csrfToken?.();
    if (token && !["GET", "HEAD", "OPTIONS"].includes(method)) headers.set("X-CSRF-Token", token);
    return request(input, { ...init, headers, credentials: "same-origin" });
  };
}

export const authenticatedFetch = createAuthenticatedFetch();
