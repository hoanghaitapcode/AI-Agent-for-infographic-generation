import { describe, it, expect } from "vitest";
import { detectPromptLanguage, getPromptErrorTitle, getPromptErrorDescription, ERROR_TITLES, ERROR_DESCRIPTIONS } from "./language";

describe("detectPromptLanguage", () => {
  it("detects Vietnamese for accented prompt", () => {
    expect(detectPromptLanguage("Quy trình sản xuất cà phê")).toBe("vi");
    expect(detectPromptLanguage("Một bức tranh phong cảnh thiên nhiên tươi đẹp")).toBe("vi");
    expect(detectPromptLanguage("sơ đồ hệ thống điện năng lượng mặt trời")).toBe("vi");
  });

  it("detects Vietnamese for unaccented prompt with Vietnamese words", () => {
    expect(detectPromptLanguage("tao anh quy trinh san xuat")).toBe("vi");
    expect(detectPromptLanguage("hinh anh dep cua que huong")).toBe("vi");
  });

  it("detects English for English prompt", () => {
    expect(detectPromptLanguage("A modern infographic of solar renewable energy")).toBe("en");
    expect(detectPromptLanguage("Cat astronaut in space, watercolor illustration")).toBe("en");
    expect(detectPromptLanguage("Step-by-step coffee manufacturing process")).toBe("en");
  });

  it("defaults to vi for empty or whitespace prompt", () => {
    expect(detectPromptLanguage("")).toBe("vi");
    expect(detectPromptLanguage(null)).toBe("vi");
    expect(detectPromptLanguage("   ")).toBe("vi");
  });
});

describe("getPromptErrorTitle and getPromptErrorDescription", () => {
  it("returns English title and description when prompt is in English", () => {
    const enPrompt = "A futuristic city with flying vehicles";
    const title = getPromptErrorTitle("insufficient_balance", enPrompt);
    expect(title).toBe(ERROR_TITLES.en.insufficient_balance);
    expect(title).toBe("Insufficient AI balance");

    const desc = getPromptErrorDescription("insufficient_balance", enPrompt);
    expect(desc).toBe(ERROR_DESCRIPTIONS.en.insufficient_balance);
  });

  it("returns Vietnamese title and description when prompt is in Vietnamese", () => {
    const vnPrompt = "Quy trình xử lý nước thải công nghiệp";
    const title = getPromptErrorTitle("insufficient_balance", vnPrompt);
    expect(title).toBe(ERROR_TITLES.vi.insufficient_balance);
    expect(title).toBe("Số dư tài khoản AI không đủ");

    const desc = getPromptErrorDescription("insufficient_balance", vnPrompt);
    expect(desc).toBe(ERROR_DESCRIPTIONS.vi.insufficient_balance);
  });

  it("preserves backendError if provided, but translates raw English content filter message for Vietnamese prompt", () => {
    const enPrompt = "A beautiful sunset";
    const backendMsg = "Custom upstream provider error message";
    const desc = getPromptErrorDescription("provider_unavailable", enPrompt, backendMsg);
    expect(desc).toBe(backendMsg);

    const vnPrompt = "Một bức tranh sinh động về lễ hội truyền thống";
    const rawFilterMsg = "Mô tả vi phạm chính sách an toàn nội dung của nhà cung cấp ảnh: Your prompt was rejected by the content filter, which did not report a category.";
    const vnDesc = getPromptErrorDescription("content_policy_violation", vnPrompt, rawFilterMsg);
    expect(vnDesc).toBe(ERROR_DESCRIPTIONS.vi.content_policy_violation);
    expect(vnDesc).toContain("bộ lọc an toàn nội dung từ chối");
  });
});
