import type { DecodeFn, TransportOptions, TransportRequest } from "./transport";
import { TransportError } from "./transport";

export type FakeCall = {
  path: string;
  options: TransportOptions;
  method: string;
  headers: Headers;
  body?: unknown;
  bodyText?: string;
};

export type FakeResponse =
  | { ok: true; status?: number; body?: unknown; headers?: Record<string, string> }
  | { ok: false; status: number; body?: unknown; message?: string; code?: string; currentRevision?: number }
  | { hang: true }
  | { network: true }
  | { malformed: true; status?: number };

export type FakeHandler = (call: FakeCall) => FakeResponse | Promise<FakeResponse> | undefined;

export type FakeTransport = TransportRequest & {
  calls: FakeCall[];
  reset: () => void;
};

/**
 * Fake HTTP transport for tests. Same signature as production `request`.
 * Supports hang (ignore abort + deadline), network failure, and malformed bodies.
 * Never auto-retries.
 */
export function createFakeTransport(handler: FakeHandler = () => ({ ok: true, body: {} })): FakeTransport {
  const calls: FakeCall[] = [];

  const transport = (async <T,>(
    path: string,
    options: TransportOptions = {},
    decode: DecodeFn<T>,
  ): Promise<T> => {
    const headers = new Headers(options.headers);
    const bodyText = typeof options.body === "string" ? options.body
      : options.body !== undefined && options.body !== null && !(options.body instanceof FormData)
        ? JSON.stringify(options.body)
        : undefined;
    const call: FakeCall = {
      path,
      options,
      method: (options.method ?? "GET").toUpperCase(),
      headers,
      body: options.body,
      bodyText,
    };
    calls.push(call);

    const result = await handler(call);
    const response = result ?? { ok: true, body: {} };

    if ("hang" in response) {
      return await new Promise<T>((_, reject) => {
        options.signal?.addEventListener("abort", () => {
          reject(new TransportError("cancelled", "Request cancelled.", { code: String(options.signal?.reason ?? "cancelled") }));
        });
      });
    }

    if ("network" in response) {
      throw new TransportError("network", "Network error while calling the API.");
    }

    if (!("ok" in response) || response.ok) {
      const status = ("status" in response && response.status) || 200;
      const body = "body" in response ? response.body : {};
      const headers = ("headers" in response && response.headers) ? response.headers : {};
      if (status === 204) return decode({ status, body: undefined, headers: new Headers() });
      try {
        return decode({ status, body, headers: new Headers(headers) });
      } catch (cause) {
        if (cause instanceof TransportError) throw cause;
        throw new TransportError("invalid_response", "API returned an unexpected payload.", { status, cause });
      }
    }

    const status = response.status;
    if (options.timeoutMs && options.signal?.aborted && options.signal.reason === "timeout") {
      throw new TransportError("timeout", "Request deadline exceeded.", { status });
    }
    throw new TransportError("http", response.message ?? `Request failed with status ${status}.`, {
      status,
      code: response.code,
      currentRevision: response.currentRevision,
      httpMessage: response.message,
    });
  }) as FakeTransport;

  transport.calls = calls;
  transport.reset = () => { calls.length = 0; };
  return transport;
}
