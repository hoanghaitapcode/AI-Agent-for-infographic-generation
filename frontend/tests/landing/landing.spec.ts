import { expect, test, stubPublicAPI } from "../fixtures";

test.beforeEach(async ({ page }) => { await stubPublicAPI(page); });

for (const theme of ["light", "dark"] as const) test(`landing ${theme} fits mobile, tablet and desktop without horizontal overflow`, async ({ page, context, baseURL }, info) => {
  await context.addCookies([{ name: "infocraft_theme", value: theme, url: baseURL! }]);
  const errors: string[] = [];
  page.on("pageerror", error => errors.push(error.message));
  for (const width of [320, 360, 375, 390, 414, 600, 768, 850, 1024, 1440, 1920]) {
    await page.setViewportSize({ width, height: 900 });
    await page.goto("/");
    await expect(page.getByRole("heading", { level: 1 })).toContainText("Kể chuyện bằng infographic.");
    await expect(page).toHaveURL(/\/$/);
    await expect(page.locator("html")).toHaveAttribute("data-theme", theme);
    await expect(page.locator(".landing-theme").first()).toHaveCSS("background-color", theme === "dark" ? "rgb(17, 19, 21)" : "rgb(243, 244, 246)");
    await expect(page.getByRole("heading", { level: 1 })).toHaveCSS("color", theme === "dark" ? "rgb(245, 246, 247)" : "rgb(16, 19, 28)");
    await page.evaluate(() => document.fonts.ready);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `viewport ${width}`).toBe(true);
    if ([320, 390, 768, 1440].includes(width)) {
      await page.screenshot({ path: info.outputPath(`landing-${width}.png`), fullPage: true });
    }
  }
  expect(errors).toEqual([]);
});

test("gallery filter, FAQ and calls to action work", async ({ page }) => {
  await page.goto("/");
  const gallery = page.locator("#templates");
  await expect(gallery.locator("article")).toHaveCount(4);
  await page.getByRole("button", { name: "Dữ liệu", exact: true }).click();
  await expect(gallery.locator("article")).toHaveCount(1);
  await expect(gallery.getByRole("heading", { name: "Để dữ liệu lên tiếng", exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Tất cả", exact: true }).click();
  await expect(gallery.locator("article")).toHaveCount(4);
  await page.getByRole("button", { name: "Tôi có thể dùng các mẫu phía trên không?", exact: true }).click();
  await expect(page.getByText("Dữ liệu demo được lưu trong trình duyệt và tách biệt với dự án thật.", { exact: false })).toBeVisible();
  await gallery.getByRole("link", { name: "Thử chỉnh sửa mẫu", exact: true }).click();
  await expect(page).toHaveURL(/\/editor-demo$/);
  await page.goto("/");
  await page.getByRole("link", { name: "Bắt đầu sáng tạo", exact: true }).click();
  await expect(page).toHaveURL(/\/register$/);
});

test("mobile menu supports navigation, dismissal and focus restoration", async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 800 });
  await page.goto("/");
  const trigger = page.getByRole("button", { name: "Mở menu" });
  await trigger.click();
  await expect(page.getByRole("dialog")).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(trigger).toBeFocused();
  await trigger.click();
  await page.getByRole("navigation", { name: "Điều hướng mobile" }).getByRole("link", { name: "Mẫu thiết kế" }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(page).toHaveURL(/#templates$/);
  await trigger.click();
  await page.getByRole("navigation", { name: "Điều hướng mobile" }).getByRole("link", { name: "Đăng nhập" }).click();
  await expect(page).toHaveURL(/\/login$/);
});
