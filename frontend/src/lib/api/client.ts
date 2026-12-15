import {
  TransportError, assertSameOriginBase, createBrowserTransport, transport, type TransportOptions,
} from "./transport";

/**
 * Typed API error surface shared by domain clients (auth/projects/artifacts).
 * Transport classification is normalized to status + stable code.
 */
export class APIError extends Error {
  readonly currentRevision?: number;
  readonly httpMessage?: string;

  constructor(public readonly status: number, public readonly code: string, message: string,
    details: { cause?: unknown; currentRevision?: number; httpMessage?: string } = {}) {
    super(message, { cause: details.cause });
    this.name = "APIError";
    this.currentRevision = details.currentRevision;
    this.httpMessage = details.httpMessage;
  }
}

function toApiError(error: unknown): APIError {
  if (error instanceof APIError) return error;
  if (error instanceof TransportError) {
    return new APIError(error.status ?? 0, error.code ?? (error.kind === "http" ? "request_failed" : error.kind), error.message,
      { cause: error, currentRevision: error.currentRevision, httpMessage: error.httpMessage });
  }
  if (error instanceof DOMException && (error.name === "AbortError" || error.name === "TimeoutError")) {
    return new APIError(0, error.name === "TimeoutError" ? "timeout" : "cancelled", error.message);
  }
  return new APIError(0, "network", "Không thể kết nối máy chủ.");
}

export function readJsonObject(value: unknown): Record<string, unknown> {
  if (typeof value !== "object" || value === null || Array.isArray(value)) {
    throw new TypeError("Expected a JSON object.");
  }
  return value as Record<string, unknown>;
}

/** Feature endpoints decode the response before publishing it to the UI. */
export function createJsonRequest(fetchImpl?: typeof fetch) {
  const send = fetchImpl ? createBrowserTransport(fetchImpl) : transport;
  return async function request<T>(endpoint: string, options: TransportOptions, decode: (value: unknown) => T): Promise<T> {
    assertSameOriginBase();
    try {
      return await send(endpoint, options, ({ body }) => decode(body));
    } catch (error) {
      throw toApiError(error);
    }
  };
}

export const requestJson = createJsonRequest();
