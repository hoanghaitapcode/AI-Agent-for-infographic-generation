import { expect, test } from "@playwright/test";

test("projects keeps the real login boundary when no session exists", async ({ page }) => {
  await page.route("**/api/v1/auth/me", route => route.fulfill({
    status: 401, json: { error: { code: "unauthenticated", message: "Authentication required." } },
  }));
  await page.goto("/projects");
  await expect(page).toHaveURL(/\/login$/);
});

test("demo save, conflict, preview cancel and confirmed apply work in the Next app", async ({ page, context }, info) => {
  // UI fixture only: this suite does not claim to validate real session authentication.
  await page.route("**/api/v1/auth/me", route => route.fulfill({
    json: { user: { id: "demo-user", email: "demo@infocraft.invalid", displayName: "Demo user" } },
  }));
  await page.goto("/projects");
  await expect(page.getByText("Demo user", { exact: true })).toBeVisible();
  await page.getByRole("link", { name: "Mở demo editor TV2" }).click();
  await expect(page.getByRole("status")).toHaveText("Đã lưu · phiên bản 1");
  const b = await context.newPage(); await b.goto("/editor-demo");
  await expect(b.getByRole("status")).toHaveText("Đã lưu · phiên bản 1");
  await page.getByLabel("Tiêu đề", { exact: true }).fill("Tiêu đề demo đã lưu");
  await b.getByLabel("Tiêu đề", { exact: true }).fill("Draft B");
  await page.getByRole("button", { name: "Lưu", exact: true }).click();
  await expect(page.getByRole("status")).toHaveText("Đã lưu · phiên bản 2");
  await page.reload();
  await expect(page.getByLabel("Tiêu đề", { exact: true })).toHaveValue("Tiêu đề demo đã lưu");
  await b.getByRole("button", { name: "Lưu", exact: true }).click();
  await expect(b.getByRole("region", { name: "Lưu tài liệu" }).getByRole("alert")).toContainText("phiên khác");
  await expect(b.getByLabel("Tiêu đề", { exact: true })).toHaveValue("Draft B");
  await page.getByLabel("Yêu cầu chỉnh sửa", { exact: true }).fill("Đổi tiêu đề thành: Infographic dễ hiểu");
  await page.getByRole("button", { name: "Tạo đề xuất", exact: true }).click();
  await expect(page.getByRole("region", { name: "Xem trước thay đổi" })).toContainText("Infographic dễ hiểu");
  await expect(page.getByLabel("Tiêu đề", { exact: true })).toHaveValue("Tiêu đề demo đã lưu");
  await page.getByRole("button", { name: "Hủy đề xuất", exact: true }).click();
  await expect(page.getByRole("status")).toHaveText("Đã lưu · phiên bản 2");
  await page.getByRole("button", { name: "Tạo đề xuất", exact: true }).click();
  await page.screenshot({ path: info.outputPath("proposal-preview.png"), fullPage: true });
  await page.getByRole("button", { name: "Xác nhận áp dụng", exact: true }).click();
  await expect(page.getByRole("status")).toHaveText("Đã lưu · phiên bản 3");
  await page.reload();
  await expect(page.getByLabel("Tiêu đề", { exact: true })).toHaveValue("Infographic dễ hiểu");
  await b.close();
});
