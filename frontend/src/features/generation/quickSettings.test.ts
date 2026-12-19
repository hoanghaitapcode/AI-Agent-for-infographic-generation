import { expect, it } from "vitest";
import { quickSettings } from "./quickSettings";

it("restores only supported controls and the billing reference, never a key", () => {
  expect(quickSettings({ aspectRatio:"1:1", quality:"high", resolution:"bogus",
    selected:{source:"user", provider:"gemini", credentialId:"ref", apiKey:"secret"} }))
    .toEqual({aspectRatio:"1:1", quality:"high", resolution:"1k",
      selected:{source:"user", provider:"gemini", credentialId:"ref"}});
});
