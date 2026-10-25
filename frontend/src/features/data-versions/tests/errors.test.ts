import { describe, expect, it } from "vitest";
import { hasRestoreGuidance, versionErrorKind } from "../errors";

describe("versionErrorKind (R12)", () => {
  it("maps status and code combinations to stable kinds", () => {
    expect(versionErrorKind({ status: 401 })).toBe("session");
    expect(versionErrorKind({ code: "unauthenticated" })).toBe("session");
    expect(versionErrorKind({ status: 409 })).toBe("revisionConflict");
    expect(versionErrorKind({ code: "revision_conflict" })).toBe("revisionConflict");
    expect(versionErrorKind({ status: 422 })).toBe("locked");
    expect(versionErrorKind({ code: "invalid_document" })).toBe("locked");
    expect(versionErrorKind({ code: "network_error" })).toBe("network");
    expect(versionErrorKind({ code: "timeout" })).toBe("network");
    expect(versionErrorKind({ name: "TypeError", message: "fetch failed" })).toBe("network");
    expect(versionErrorKind({ code: "dirty_draft" })).toBe("exportFailed");
    expect(versionErrorKind({ code: "canvas_error" })).toBe("exportFailed");
    expect(versionErrorKind({ code: "asset_load_failed" })).toBe("exportFailed");
    expect(versionErrorKind({ code: "request_failed" })).toBe("loadFailed");
    expect(versionErrorKind({ code: "dependency_unavailable" })).toBe("loadFailed");
    expect(versionErrorKind({ code: "not_found" })).toBe("loadFailed");
    expect(versionErrorKind({ code: "invalid_response" })).toBe("loadFailed");
  });

  it("accepts a bare code string and never keys off raw message text", () => {
    expect(versionErrorKind("revision_conflict")).toBe("revisionConflict");
    expect(versionErrorKind("unauthenticated")).toBe("session");
    // Raw Vietnamese/English server messages must not decide the kind.
    expect(versionErrorKind({ message: "lock violation: element locked" })).toBe("unknown");
    expect(versionErrorKind({ message: "Phiên đăng nhập hết hạn" })).toBe("unknown");
    expect(versionErrorKind(new Error("Đăng nhập lại"))).toBe("unknown");
    expect(versionErrorKind(undefined)).toBe("unknown");
  });

  it("offers guidance only for recoverable restore kinds", () => {
    expect(hasRestoreGuidance("locked")).toBe(true);
    expect(hasRestoreGuidance("revisionConflict")).toBe(true);
    expect(hasRestoreGuidance("session")).toBe(true);
    expect(hasRestoreGuidance("network")).toBe(true);
    expect(hasRestoreGuidance("unknown")).toBe(false);
    expect(hasRestoreGuidance("loadFailed")).toBe(false);
    expect(hasRestoreGuidance("exportFailed")).toBe(false);
  });
});
