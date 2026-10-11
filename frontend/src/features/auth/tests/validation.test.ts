import { describe, expect, it } from "vitest";
import { APIError } from "@/lib/api/client";
import { authFailure, safeAuthDestination, validateAuth, type AuthValues } from "../validation";

const valid: AuthValues = { email: "ban@example.com", displayName: "Nguyễn An", password: "Infocraft123!", confirmPassword: "Infocraft123!" };

describe("auth validation and redirect boundaries", () => {
  it("validates whitespace-only names and malformed emails before making a request", () => {
    expect(validateAuth({ ...valid, displayName: "   ", email: "not-an-email" }, "register")).toMatchObject({ displayName: expect.any(String), email: expect.any(String) });
  });
  it("checks UTF-8 name/password limits without trimming the password", () => {
    expect(validateAuth({ ...valid, displayName: "ệ".repeat(34) }, "register").displayName).toBeTruthy();
    expect(validateAuth({ ...valid, password: "ệ".repeat(25) }, "register").password).toBeTruthy();
    expect(validateAuth({ ...valid, password: "a".repeat(72), confirmPassword: "a".repeat(72) }, "register")).toEqual({});
  });
  it("does not enforce registration rules on existing login passwords", () => {
    expect(validateAuth({ ...valid, password: "short", confirmPassword: "" }, "login")).toEqual({});
  });
  it("requires a matching confirmation", () => {
    expect(validateAuth({ ...valid, confirmPassword: "other" }, "register").confirmPassword).toBeTruthy();
  });
  it.each(["https://example.com", "//example.com", "/\\example.com", "/login", "/register?next=/", "/projects\n"]) ("rejects external or looping destination %s", destination => {
    expect(safeAuthDestination(destination)).toBe("/projects");
  });
  it("allows local editor destinations with query and fragment", () => {
    expect(safeAuthDestination("/projects/abc/edit?tab=layers#canvas")).toBe("/projects/abc/edit?tab=layers#canvas");
  });
  it("maps server codes while preserving the difference between auth and service errors", () => {
    expect(authFailure(new APIError(409, "email_exists", "server")).fields?.email).toBe("auth.errors.emailExists");
    expect(authFailure(new APIError(401, "invalid_credentials", "server")).message).toBe("auth.errors.credentials");
    expect(authFailure(new APIError(401, "account_disabled", "server")).message).toBe("auth.errors.disabled");
    expect(authFailure(new APIError(500, "internal_error", "server")).message).toBe("auth.errors.server");
    expect(authFailure(new TypeError("Failed to fetch")).message).toBe("auth.errors.network");
  });
});
