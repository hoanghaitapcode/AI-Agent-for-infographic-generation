import { describe, expect, it } from "vitest";
import { resolveImageBilling, selectImageBillingSource, showGpti2Estimate, type ImageCredentialsState } from "./model";

const credentials: ImageCredentialsState = {
  status: "ready",
  credentials: [
    { id: "example-openai", provider: "openai", label: "Personal", status: "active" },
    { id: "example-gpti2", provider: "gpti2", label: "Personal", status: "active" },
    { id: "example-revoked", provider: "openai", label: "Retired", status: "revoked" },
  ],
};

describe("image billing selection", () => {
  it("keeps personal keys usable when the platform is unavailable", () => {
    const selected = { source: "user", provider: "openai", credentialId: "example-openai" } as const;
    expect(resolveImageBilling(selected, credentials, false)).toEqual({ billing: selected, issue: null });
    expect(resolveImageBilling({ source: "platform" }, credentials, false)).toEqual({
      billing: null,
      issue: "platformUnavailable",
    });
  });

  it("does not fall back for revoked, wrong-provider, or stale selections", () => {
    for (const id of ["example-revoked", "example-gpti2", "missing"]) {
      expect(resolveImageBilling({ source: "user", provider: "openai", credentialId: id }, credentials, true))
        .toEqual({ billing: null, issue: "unavailableCredential" });
    }
    const selected = { source: "user", provider: "openai", credentialId: "example-openai" } as const;
    expect(resolveImageBilling(selected, { status: "error" }, true).billing).toBeNull();
  });

  it("requires an explicit key selection even when exactly one active choice exists", () => {
    const selection = selectImageBillingSource("openai");
    expect(selection).toEqual({ source: "user", provider: "openai", credentialId: null });
    expect(resolveImageBilling(selection, credentials, true)).toEqual({ billing: null, issue: "chooseCredential" });
  });

  it("only permits GPTi2 estimates for a valid GPTi2 billing configuration", () => {
    expect(showGpti2Estimate(null)).toBe(false);
    expect(showGpti2Estimate({ source: "platform" })).toBe(true);
    expect(showGpti2Estimate({ source: "user", provider: "gpti2", credentialId: "test" })).toBe(true);
    for (const provider of ["openai", "gemini"] as const) {
      expect(showGpti2Estimate({ source: "user", provider, credentialId: "test" })).toBe(false);
    }
  });
});
