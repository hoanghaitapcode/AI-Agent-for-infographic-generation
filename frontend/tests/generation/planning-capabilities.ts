import type { CapabilitiesResponse } from "../../src/features/images/api";

export const planningCapabilities = {
  providerMode: "mock",
  imageGeneration: {
    available: true,
    providerMode: "mock",
    layouts: [{
      id: "linear-progression", vi: "Quy trình tuần tự", en: "Linear progression",
      instruction: "Place the steps in sequence.",
    }],
  },
} satisfies CapabilitiesResponse;
