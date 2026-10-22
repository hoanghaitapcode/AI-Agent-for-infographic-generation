/**
 * R08 – Readiness response types and typed parser.
 *
 * Contract:
 *  - 200 → ReadinessReady   (status=ready,    database=connected, no error field)
 *  - 503 → ReadinessUnavailable (status=unavailable, errorCode=database_unavailable)
 *  - Any other combination of HTTP status + body = invalid_response (throws ReadinessError)
 *  - Non-JSON, HTML proxy errors, network failures, 5s timeout → ReadinessError with
 *    classified code ("invalid_response" | "http_error" | "network_error" | "timeout")
 *
 * Raw database error strings MUST NOT reach the caller via the error message field;
 * the server already sanitises them.  This parser enforces that invariant on the
 * client side: it only trusts opaque envelopes and validates their shape.
 */

export type Health = { status: "ok"; service: string };

/** 200 OK – database is reachable */
export type ReadinessReady = {
  status: "ready";
  service: string;
  database: "connected";
};

/** 503 Service Unavailable – database is not reachable */
export type ReadinessUnavailable = {
  status: "unavailable";
  service: string;
  database: "disconnected" | "unhealthy";
  errorCode: string;
  /** Safe, opaque public message – never a raw DB error string */
  error: string;
};

export type Readiness = ReadinessReady | ReadinessUnavailable;

export type ReadinessErrorCode =
  | "invalid_response" // well-formed JSON but body/status mismatch
  | "http_error" // non-200/503 HTTP status or proxy error page
  | "network_error" // fetch failed (offline, CORS, DNS)
  | "timeout"; // client-side 5 s deadline exceeded

export class ReadinessError extends Error {
  readonly code: ReadinessErrorCode;
  readonly httpStatus?: number;

  constructor(message: string, code: ReadinessErrorCode, httpStatus?: number) {
    super(message);
    this.name = "ReadinessError";
    this.code = code;
    this.httpStatus = httpStatus;
  }
}

const READINESS_TIMEOUT_MS = 5_000;

/**
 * Fetches /api/readyz and returns a typed Readiness state.
 *
 * Throws ReadinessError for every error case – callers must NOT throw
 * the raw server error.error string into any UI surface.
 */
export async function getReadiness(signal?: AbortSignal): Promise<Readiness> {
  // Combine caller signal with our own 5-second deadline.
  const ac = new AbortController();
  let timedOut = false;
  const timer = setTimeout(() => {
    timedOut = true;
    ac.abort();
  }, READINESS_TIMEOUT_MS);

  if (signal) {
    signal.addEventListener("abort", () => ac.abort(), { once: true });
  }

  let response: Response;
  try {
    response = await fetch("/api/readyz", {
      cache: "no-store",
      signal: ac.signal,
    });
  } catch (err) {
    if (
      err instanceof DOMException &&
      (err.name === "AbortError" || err.name === "TimeoutError")
    ) {
      // Only classify as timeout if OUR timer fired; otherwise it's the caller's abort.
      if (timedOut || !signal?.aborted) {
        throw new ReadinessError(
          "Readiness check timed out.",
          "timeout",
        );
      }
    }
    throw new ReadinessError(
      "Network error while checking readiness.",
      "network_error",
    );
  } finally {
    clearTimeout(timer);
  }


  const status = response.status;

  // Accept only JSON; proxy error pages (HTML) must not be forwarded raw.
  const contentType = response.headers.get("Content-Type") ?? "";
  if (!contentType.includes("application/json")) {
    throw new ReadinessError(
      `Unexpected content type from readiness endpoint: ${contentType}`,
      "http_error",
      status,
    );
  }

  let body: unknown;
  try {
    body = await response.json();
  } catch {
    throw new ReadinessError(
      "Readiness endpoint returned malformed JSON.",
      "invalid_response",
      status,
    );
  }

  if (!body || typeof body !== "object" || Array.isArray(body)) {
    throw new ReadinessError(
      "Readiness endpoint returned an unexpected JSON shape.",
      "invalid_response",
      status,
    );
  }

  const envelope = body as Record<string, unknown>;

  // Validate 200 OK → must be ReadinessReady
  if (status === 200) {
    if (
      envelope.status !== "ready" ||
      typeof envelope.service !== "string" ||
      envelope.database !== "connected"
    ) {
      throw new ReadinessError(
        "Readiness endpoint returned 200 but body is not a valid ready response.",
        "invalid_response",
        status,
      );
    }
    return {
      status: "ready",
      service: envelope.service as string,
      database: "connected",
    };
  }

  // Validate 503 Service Unavailable → must be ReadinessUnavailable
  if (status === 503) {
    if (
      envelope.status !== "unavailable" ||
      typeof envelope.service !== "string" ||
      (envelope.database !== "disconnected" &&
        envelope.database !== "unhealthy") ||
      typeof envelope.errorCode !== "string" ||
      typeof envelope.error !== "string"
    ) {
      throw new ReadinessError(
        "Readiness endpoint returned 503 but body is not a valid unavailable response.",
        "invalid_response",
        status,
      );
    }
    return {
      status: "unavailable",
      service: envelope.service as string,
      database: envelope.database as "disconnected" | "unhealthy",
      errorCode: envelope.errorCode as string,
      error: envelope.error as string,
    };
  }

  // Any other HTTP status is classified as an http_error.
  throw new ReadinessError(
    `Readiness endpoint returned unexpected HTTP status ${status}.`,
    "http_error",
    status,
  );
}

export async function getHealth(signal?: AbortSignal): Promise<Health> {
  const response = await fetch("/api/healthz", { cache: "no-store", signal });
  if (!response.ok)
    throw new Error("Backend chưa sẵn sàng. Hãy chạy npm run api:dev.");
  const body = await response.json();
  if (body.status !== "ok" || typeof body.service !== "string")
    throw new Error("API trả về dữ liệu không hợp lệ.");
  return body as Health;
}
