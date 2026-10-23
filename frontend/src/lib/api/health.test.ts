/**
 * R08-T06 / T07 / T08 – Frontend readiness parser tests
 *
 * T06: Valid 200 ready and 503 unavailable → typed state, no raw DB strings exposed
 * T07: Malformed JSON, inconsistent envelope, HTML proxy response → ReadinessError with classified code
 * T08: Network error, timeout → ReadinessError with network_error / timeout code
 */
import { describe, expect, it, vi, beforeEach, afterEach } from "vitest";
import {
  getReadiness,
  ReadinessError,
  type Readiness,
} from "./health";

// ──────────────────────────────────────────────────────────────────────────────
// Helpers
// ──────────────────────────────────────────────────────────────────────────────

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json; charset=utf-8" },
  });
}

function htmlResponse(status = 502): Response {
  return new Response("<html><body>Bad Gateway</body></html>", {
    status,
    headers: { "Content-Type": "text/html; charset=utf-8" },
  });
}

// ──────────────────────────────────────────────────────────────────────────────
// R08-T06: Valid 200 / 503 → typed state, no raw DB text thrown
// ──────────────────────────────────────────────────────────────────────────────
describe("R08-T06 getReadiness – valid 200 and 503 responses", () => {
  it("200 ready → ReadinessReady with status=ready and database=connected", async () => {
    const ready = {
      status: "ready",
      service: "infocraft-api",
      database: "connected",
    };
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(jsonResponse(ready, 200)));

    const result = await getReadiness();

    expect(result.status).toBe("ready");
    expect(result.database).toBe("connected");
    expect(result.service).toBe("infocraft-api");
    // Must not have error field on success
    expect("error" in result).toBe(false);

    vi.unstubAllGlobals();
  });

  it("503 unavailable (disconnected) → ReadinessUnavailable, error is opaque safe string", async () => {
    const unavailable = {
      status: "unavailable",
      service: "infocraft-api",
      database: "disconnected",
      errorCode: "database_unavailable",
      error: "Database is unavailable.",
    };
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(jsonResponse(unavailable, 503)),
    );

    const result = (await getReadiness()) as Extract<
      Readiness,
      { status: "unavailable" }
    >;

    expect(result.status).toBe("unavailable");
    expect(result.database).toBe("disconnected");
    expect(result.errorCode).toBe("database_unavailable");
    // The error field must be the safe opaque string, not raw DB output
    expect(result.error).toBe("Database is unavailable.");
    // Must not contain any raw DB details
    expect(result.error).not.toMatch(/postgres:|pq:|FATAL|password|secret|user:/i);

    vi.unstubAllGlobals();
  });

  it("503 unavailable (unhealthy) → ReadinessUnavailable with database=unhealthy", async () => {
    const unavailable = {
      status: "unavailable",
      service: "infocraft-api",
      database: "unhealthy",
      errorCode: "database_unavailable",
      error: "Database is unavailable.",
    };
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(jsonResponse(unavailable, 503)),
    );

    const result = (await getReadiness()) as Extract<
      Readiness,
      { status: "unavailable" }
    >;
    expect(result.status).toBe("unavailable");
    expect(result.database).toBe("unhealthy");

    vi.unstubAllGlobals();
  });
});

// ──────────────────────────────────────────────────────────────────────────────
// R08-T07: Malformed / inconsistent / HTML → ReadinessError classified
// ──────────────────────────────────────────────────────────────────────────────
describe("R08-T07 getReadiness – malformed / inconsistent / HTML responses", () => {
  it("200 with body status=unavailable → invalid_response (status/body mismatch)", async () => {
    const mismatch = {
      status: "unavailable",
      service: "infocraft-api",
      database: "disconnected",
      errorCode: "database_unavailable",
      error: "Database is unavailable.",
    };
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(jsonResponse(mismatch, 200)),
    );

    await expect(getReadiness()).rejects.toMatchObject({
      code: "invalid_response",
      httpStatus: 200,
    });

    vi.unstubAllGlobals();
  });

  it("503 with body status=ready → invalid_response (status/body mismatch)", async () => {
    const mismatch = {
      status: "ready",
      service: "infocraft-api",
      database: "connected",
    };
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(jsonResponse(mismatch, 503)),
    );

    await expect(getReadiness()).rejects.toMatchObject({
      code: "invalid_response",
      httpStatus: 503,
    });

    vi.unstubAllGlobals();
  });

  it("HTML proxy 502 → http_error (not rendered raw HTML)", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(htmlResponse(502)),
    );

    const err = await getReadiness().catch((e) => e);
    expect(err).toBeInstanceOf(ReadinessError);
    expect((err as ReadinessError).code).toBe("http_error");
    expect((err as ReadinessError).httpStatus).toBe(502);
    // Error message must not contain raw HTML
    expect((err as ReadinessError).message).not.toMatch(/<html/i);

    vi.unstubAllGlobals();
  });

  it("malformed JSON body → invalid_response", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response("not-json{{{", {
          status: 200,
          headers: { "Content-Type": "application/json" },
        }),
      ),
    );

    await expect(getReadiness()).rejects.toMatchObject({
      code: "invalid_response",
    });

    vi.unstubAllGlobals();
  });

  it("503 missing required fields → invalid_response", async () => {
    // Missing errorCode and error fields
    const incomplete = {
      status: "unavailable",
      service: "infocraft-api",
      database: "unhealthy",
    };
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(jsonResponse(incomplete, 503)),
    );

    await expect(getReadiness()).rejects.toMatchObject({
      code: "invalid_response",
      httpStatus: 503,
    });

    vi.unstubAllGlobals();
  });

  it("unexpected HTTP 429 → http_error", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(jsonResponse({ error: "rate limited" }, 429)),
    );

    await expect(getReadiness()).rejects.toMatchObject({
      code: "http_error",
      httpStatus: 429,
    });

    vi.unstubAllGlobals();
  });
});

// ──────────────────────────────────────────────────────────────────────────────
// R08-T08: Network error and timeout → ReadinessError classified
// ──────────────────────────────────────────────────────────────────────────────
describe("R08-T08 getReadiness – network and timeout errors", () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("network failure → network_error ReadinessError", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockRejectedValue(new TypeError("Failed to fetch")),
    );

    await expect(getReadiness()).rejects.toMatchObject({
      code: "network_error",
    });
  });

  it("5-second timeout fires → timeout ReadinessError", async () => {
    // fetch stub that correctly rejects when the AbortController signal fires
    vi.stubGlobal(
      "fetch",
      vi.fn().mockImplementation((_url: string, init?: RequestInit) => {
        return new Promise<Response>((_resolve, reject) => {
          if (init?.signal) {
            init.signal.addEventListener("abort", () => {
              reject(new DOMException("The operation was aborted.", "AbortError"));
            });
          }
        });
      }),
    );

    // Run the promise and advance time concurrently so the abort fires
    const resultPromise = getReadiness().catch((e) => e);
    await vi.advanceTimersByTimeAsync(5_001);
    const err = await resultPromise;

    expect(err).toBeInstanceOf(ReadinessError);
    expect((err as ReadinessError).code).toBe("timeout");
  }, 10_000);
});
