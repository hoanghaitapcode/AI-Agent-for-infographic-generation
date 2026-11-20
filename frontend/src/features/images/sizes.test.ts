import { describe, it, expect } from "vitest";
import {
  ASPECT_RATIOS,
  RESOLUTION_TIERS,
  QUALITY_OPTIONS,
  getImageDimensions,
  parseImageDimensions,
  type AspectRatio,
  type ResolutionTier,
} from "./sizes";

describe("sizes configuration", () => {
  it("defines exactly 8 aspect ratios", () => {
    expect(ASPECT_RATIOS).toHaveLength(8);
  });

  it("defines exactly 3 resolution tiers", () => {
    expect(RESOLUTION_TIERS).toHaveLength(3);
  });

  it("defines exactly 3 quality options", () => {
    expect(QUALITY_OPTIONS).toHaveLength(3);
  });

  it("covers all 24 size combinations accurately according to GPTi2 documentation", () => {
    const expectedTable: Record<AspectRatio, Record<ResolutionTier, string>> = {
      "1:1": { "1k": "1024x1024", "2k": "1536x1536", "4k": "2048x2048" },
      "16:9": { "1k": "1280x720", "2k": "2560x1440", "4k": "3840x2160" },
      "9:16": { "1k": "720x1280", "2k": "1440x2560", "4k": "2160x3840" },
      "4:3": { "1k": "1024x768", "2k": "2048x1536", "4k": "3200x2400" },
      "3:4": { "1k": "768x1024", "2k": "1536x2048", "4k": "2400x3200" },
      "3:2": { "1k": "1536x1024", "2k": "2400x1600", "4k": "3360x2240" },
      "2:3": { "1k": "1024x1536", "2k": "1600x2400", "4k": "2240x3360" },
      "2.35:1": { "1k": "1280x544", "2k": "2560x1088", "4k": "3840x1632" },
    };

    let totalCount = 0;
    for (const ratioConfig of ASPECT_RATIOS) {
      const ratio = ratioConfig.id;
      for (const tier of ["1k", "2k", "4k"] as ResolutionTier[]) {
        const dim = getImageDimensions(ratio, tier);
        expect(dim).toBe(expectedTable[ratio][tier]);
        totalCount++;

        const parsed = parseImageDimensions(dim);
        expect(parsed).not.toBeNull();
        expect(parsed?.ratio).toBe(ratio);
        expect(parsed?.resolution).toBe(tier);
      }
    }
    expect(totalCount).toBe(24);
  });

  it("handles fallback and invalid dimension strings gracefully", () => {
    expect(getImageDimensions("non_existent" as AspectRatio, "1k")).toBe("1024x1024");
    expect(parseImageDimensions("invalid_dim")).toBeNull();
    expect(parseImageDimensions("")).toBeNull();
    expect(parseImageDimensions(undefined)).toBeNull();
  });
});
