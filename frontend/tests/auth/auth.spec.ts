import { expect, test, stubPublicAPI, type Page } from "../fixtures";

test.beforeEach(async ({ page }) => { await stubPublicAPI(page); });

const user = { id: "11111111-1111-4111-8111-111111111111", email: "ban@example.com", displayName: "Nguyễn An" };

// HTTP fixtures match the Go handler. No real accounts are created by this suite.
async function authBackend(page: Page, options: { failure?: "invalid_credentials" | "email_exists" | "account_disabled" | "offline" | "server"; delay?: number; brokenSession?: boolean; linkGoogle?: boolean } = {}) {
  let submissions = 0;
  await page.route("**/api/v1/auth/**", async route => {
    const path = new URL(route.request().url()).pathname;
    if (path.endsWith("/me")) {
      if (options.brokenSession) return route.fulfill({ status: 500, json: { error: { code: "internal_error", message: "Unable to complete the request." } } });
      const active = (route.request().headers().cookie || "").includes("infocraft_session=test-session");
      return route.fulfill(active ? { json: { user } } : { status: 401, json: { error: { code: "unauthenticated", message: "Authentication required." } } });
    }
    if (path.endsWith("/logout")) return route.fulfill({ json: { message: "Logged out successfully" }, headers: { "Set-Cookie": "infocraft_session=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax" } });
    if (!["/api/v1/auth/login", "/api/v1/auth/register"].includes(path) || route.request().method() !== "POST") return route.fallback();
    submissions++;
    if (options.delay) await new Promise(resolve => setTimeout(resolve, options.delay));
    if (options.failure === "offline") return route.abort("internetdisconnected");
    if (options.failure) return route.fulfill({ status: options.failure === "email_exists" ? 409 : options.failure === "server" ? 500 : 401, json: { error: { code: options.failure === "server" ? "internal_error" : options.failure, message: "Server error" } } });
    const body = route.request().postDataJSON();
    expect(body.email).toBe(user.email);
    expect(body.password).toBe("Infocraft123!");
    expect(body.linkGoogle).toBe(options.linkGoogle ? true : undefined);
    if (path.endsWith("/register")) expect(body.displayName).toBe(user.displayName);
    return route.fulfill({ status: path.endsWith("/register") ? 201 : 200, json: { user }, headers: { "Set-Cookie": "infocraft_session=test-session; Path=/; HttpOnly; SameSite=Lax" } });
  });
  return () => submissions;
}

async function fill(page: Page, registering = false) {
  if (registering) await page.getByLabel("Tên hiển thị", { exact: true }).fill(" Nguyễn An ");
  await page.getByLabel("Email", { exact: true }).fill(" BAN@example.com ");
  await page.getByLabel("Mật khẩu", { exact: true }).fill("Infocraft123!");
  if (registering) await page.getByLabel("Xác nhận mật khẩu", { exact: true }).fill("Infocraft123!");
}

test("both auth screens fit small mobile through desktop and support password visibility", async ({ page }, info) => {
  await authBackend(page);
  for (const route of ["/login", "/register"]) {
    for (const width of [320, 360, 375, 390, 414, 600, 768, 1024, 1440]) {
      await page.setViewportSize({ width, height: 800 });
      await page.goto(route);
      await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `${route} at ${width}`).toBe(true);
      if ([390, 1440].includes(width)) await page.screenshot({ path: info.outputPath(`${route.slice(1)}-${width}.png`), fullPage: true });
    }
    const password = page.getByLabel("Mật khẩu", { exact: true });
    await password.fill("KeepMyPassword");
    await expect(password).toHaveAttribute("type", "password");
    await page.getByRole("button", { name: "Hiện mật khẩu", exact: true }).click();
    await expect(password).toHaveAttribute("type", "text");
    await page.getByRole("button", { name: "Ẩn mật khẩu", exact: true }).click();
    await expect(password).toHaveValue("KeepMyPassword");
    await expect(password).toHaveAttribute("type", "password");
  }
});

test("register validates fields before requests and focuses the first error", async ({ page }) => {
  const count = await authBackend(page);
  await page.goto("/register");
  await page.getByRole("button", { name: "Tạo tài khoản", exact: true }).click();
  await expect(page.getByLabel("Tên hiển thị", { exact: true })).toBeFocused();
  await expect(page.getByLabel("Email", { exact: true })).toHaveAttribute("aria-invalid", "true");
  await fill(page, true);
  await page.getByLabel("Xác nhận mật khẩu", { exact: true }).fill("does-not-match");
  await page.getByRole("button", { name: "Tạo tài khoản", exact: true }).click();
  await expect(page.getByText("Mật khẩu xác nhận không khớp.")).toBeVisible();
  await expect(page.getByLabel("Xác nhận mật khẩu", { exact: true })).toBeFocused();
  expect(count()).toBe(0);
});

for (const registering of [false, true]) {
  test(`${registering ? "registration" : "login"} submits once, starts a cookie session and survives reload/logout`, async ({ page, context }) => {
    const count = await authBackend(page, { delay: 700 });
    await page.goto(registering ? "/register" : "/login");
    await fill(page, registering);
    await page.locator("form").evaluate(form => { (form as HTMLFormElement).requestSubmit(); (form as HTMLFormElement).requestSubmit(); });
    await expect(page.getByRole("button", { name: registering ? "Đang tạo tài khoản…" : "Đang đăng nhập…" })).toBeDisabled();
    await expect(page.getByLabel("Email", { exact: true })).toBeDisabled();
    await expect(page).toHaveURL(/\/projects$/);
    await expect(page.getByText(user.displayName, { exact: true })).toBeVisible();
    expect(count()).toBe(1);
    expect((await context.cookies()).find(cookie => cookie.name === "infocraft_session")?.httpOnly).toBe(true);
    await page.reload();
    await expect(page.getByText(user.displayName, { exact: true })).toBeVisible();
    await page.getByRole("button", { name: "Mở tài khoản và cài đặt", exact: true }).click();
    await page.getByRole("dialog", { name: "Tài khoản & cài đặt", exact: true }).getByRole("button", { name: "Đăng xuất", exact: true }).click();
    await expect(page).toHaveURL(/\/login$/);
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  });
}

test("Google linking requires an explicit password submission and preserves the destination", async ({ page }) => {
  const count = await authBackend(page, { linkGoogle: true });
  await page.goto("/login?error=account_link_required&next=%2Ftemplates");
  await expect(page.getByText(/Xác minh tài khoản InfoCraft hiện có/)).toBeVisible();
  expect(count()).toBe(0);
  await fill(page);
  await page.getByRole("button", { name: "Liên kết Google và đăng nhập" }).click();
  await expect(page).toHaveURL(/\/templates$/);
  expect(count()).toBe(1);
});

test("Google-only users can verify by email and return to their previous destination", async ({ page }) => {
  await authBackend(page);
  const code = "a".repeat(64);
  const submissions: unknown[] = [];
  await page.route("**/api/v1/auth/login/google-recovery", route => {
    const body = route.request().postDataJSON();
    submissions.push(body);
    if (body.action === "send") return route.fulfill({ json: { message: "Recovery code sent." } });
    expect(body).toEqual({ action: "verify", code });
    return route.fulfill({ json: { user }, headers: { "Set-Cookie": "infocraft_session=test-session; Path=/; HttpOnly; SameSite=Lax" } });
  });
  await page.goto("/login?error=account_link_required&next=%2Fprojects");
  await page.getByRole("button", { name: "Xác minh qua email" }).click();
  await expect(page.getByLabel("Mật khẩu", { exact: true })).toHaveCount(0);
  await page.getByRole("button", { name: "Gửi mã xác minh" }).click();
  await page.getByLabel("Mã khôi phục").fill(code);
  await page.getByRole("button", { name: "Xác minh và liên kết Google" }).click();
  await expect(page).toHaveURL(/\/projects$/);
  await expect(page.getByText(user.displayName, { exact: true })).toBeVisible();
  expect(submissions).toEqual([{ action: "send" }, { action: "verify", code }]);
});

for (const failure of ["invalid_credentials", "account_disabled", "offline", "server"] as const) {
  test(`login keeps form data and explains ${failure}`, async ({ page }) => {
    await authBackend(page, { failure });
    await page.goto("/login");
    await fill(page);
    await page.getByRole("button", { name: "Đăng nhập", exact: true }).click();
    const alert = page.getByRole("region", { name: "Thông báo kết quả thao tác", exact: true }).getByRole("alert");
    await expect(alert).toContainText({ invalid_credentials: "không chính xác", account_disabled: "vô hiệu hóa", offline: "Không kết nối", server: "gián đoạn" }[failure]);
    await expect(alert).toBeVisible();
    await expect(page.getByLabel("Mật khẩu", { exact: true })).toHaveValue("Infocraft123!");
    await expect(page.getByRole("button", { name: "Đăng nhập", exact: true })).toBeEnabled();
    await expect(page).toHaveURL(/\/login$/);
  });
}

test("duplicate email is a field error and register/login switching preserves a safe destination", async ({ page }) => {
  await authBackend(page, { failure: "email_exists" });
  await page.goto("/register?next=%2Ftemplates");
  await fill(page, true);
  await page.getByRole("button", { name: "Tạo tài khoản", exact: true }).click();
  await expect(page.getByText("Email này đã được sử dụng.", { exact: false })).toBeVisible();
  await expect(page.getByLabel("Email", { exact: true })).toBeFocused();
  await page.getByRole("link", { name: "Đăng nhập", exact: true }).click();
  await expect(page).toHaveURL(/\/login\?next=%2Ftemplates$/);
});

test("login honors safe destinations and prevents external redirects", async ({ page }) => {
  await authBackend(page);
  await page.goto("/login?next=%2Ftemplates");
  await fill(page);
  await page.getByRole("button", { name: "Đăng nhập", exact: true }).click();
  await expect(page).toHaveURL(/\/templates$/);
  await page.goto("/login?next=https%3A%2F%2Fexample.com");
  // Existing cookie session also uses the sanitized destination.
  await expect(page).toHaveURL(/\/projects$/);
});

test("a service error checking a session offers retry instead of redirecting to login", async ({ page }) => {
  await authBackend(page, { brokenSession: true });
  await page.goto("/projects");
  await expect(page.getByRole("main").getByRole("alert")).toContainText("Không kiểm tra được phiên");
  await expect(page).toHaveURL(/\/projects$/);
  await expect(page.getByRole("button", { name: "Thử lại" })).toBeVisible();
});
