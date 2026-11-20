import { expect, test, stubPublicAPI, type Page } from "../fixtures";

test.beforeEach(async ({ page }) => { await stubPublicAPI(page); });

async function loggedOut(page: Page) {
  await page.route("**/api/v1/auth/me", route => route.fulfill({ status: 401, json: { error: { code: "unauthenticated", message: "Authentication required" } } }));
}

async function switchLanguage(page: Page, locale: "vi" | "en") {
  await page.getByRole("group", { name: /^(Ngôn ngữ|Language)$/ })
    .getByRole("button", { name: locale === "vi" ? "Tiếng Việt" : "English", exact: true }).click();
  await expect(page.locator("html")).toHaveAttribute("lang", locale);
}

test("switching language preserves form, next destination and visible validation errors", async ({ page, context }) => {
  await loggedOut(page);
  const hydration: string[] = [];
  page.on("console", event => { if (/hydrat|MISSING_MESSAGE|INVALID_MESSAGE/.test(event.text())) hydration.push(event.text()); });
  await page.goto("/register?next=%2Feditor-demo");
  await page.getByLabel("Email", { exact: true }).fill("learner@example.com");
  await page.getByRole("button", { name: "Tạo tài khoản", exact: true }).click();
  await expect(page.getByText("Nhập tên hiển thị của bạn.", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "English" }).click();
  await expect(page.locator("html")).toHaveAttribute("lang", "en");
  await switchLanguage(page, "en");
  await expect(page.getByText("Enter your display name.", { exact: true })).toBeVisible();
  await expect(page.getByLabel("Email", { exact: true })).toHaveValue("learner@example.com");
  await expect(page.getByRole("link", { name: "Log in", exact: true })).toHaveAttribute("href", "/login?next=%2Feditor-demo");
  await expect(page).toHaveTitle("Sign up | InfoCraft VI");
  await page.reload();
  await expect(page.getByRole("heading", { name: "Create account", exact: true })).toBeVisible();
  expect((await context.cookies()).find(cookie => cookie.name === "infocraft_locale")?.value).toBe("en");
  await page.getByLabel("Password", { exact: true }).fill("KeepMyPassword");
  await page.getByRole("button", { name: "Show password", exact: true }).click();
  await expect(page.getByLabel("Password", { exact: true })).toHaveAttribute("type", "text");
  expect(hydration).toEqual([]);
});

test("a gallery filter stays active when switching language", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("button", { name: "Dữ liệu", exact: true }).click();
  await page.getByRole("button", { name: "English" }).click();
  await switchLanguage(page, "en");
  await expect(page.getByRole("button", { name: "Data", exact: true })).toHaveAttribute("aria-pressed", "true");
  await expect(page.getByRole("heading", { name: "Let the data speak", exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Ideas into action", exact: true })).toHaveCount(0);
  await page.getByRole("button", { name: "All", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Ideas into action", exact: true })).toBeVisible();
});

test("an English cookie renders localized HTML and metadata on the server", async ({ request }) => {
  const response = await request.get("/login", { headers: { Cookie: "infocraft_locale=en" } });
  expect(response.status()).toBe(200);
  const html = await response.text();
  expect(html).toContain('lang="en"');
  expect(html).toContain("Welcome back.");
  expect(html).toContain("Log in | InfoCraft VI");
});

test("unsupported cookie falls back to Vietnamese", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "fr", url: baseURL! }]);
  await loggedOut(page);
  await page.goto("/login");
  await expect(page.locator("html")).toHaveAttribute("lang", "vi");
  await expect(page.getByRole("heading", { name: "Chào mừng trở lại." })).toBeVisible();
});

test("both languages fit mobile and desktop and have translated mobile navigation", async ({ page }) => {
  await loggedOut(page);
  for (const locale of ["vi", "en"] as const) {
    await page.goto("/");
    await page.getByRole("button", { name: locale === "vi" ? "Tiếng Việt" : "English" }).click();
    await expect(page.locator("html")).toHaveAttribute("lang", locale);
    await switchLanguage(page, locale);
    for (const path of ["/", "/login", "/register"]) {
      await page.goto(path);
      await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
      for (const width of [320, 360, 390, 414, 768, 1024, 1440]) {
        await page.setViewportSize({ width, height: 820 });
        expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `${path} ${locale} ${width}`).toBe(true);
      }
    }
    await page.setViewportSize({ width: 320, height: 820 });
    await page.goto("/");
    await page.getByRole("button", { name: locale === "vi" ? "Mở menu" : "Open menu", exact: true }).click();
    await expect(page.getByRole("dialog").getByRole("link", { name: locale === "vi" ? "Đăng nhập" : "Log in", exact: true })).toBeVisible();
    await page.getByRole("button", { name: locale === "vi" ? "Đóng menu" : "Close menu", exact: true }).click();
  }
});

test("changing editor language preserves an unsaved draft", async ({ page }) => {
  await page.goto("/editor-demo");
  await expect(page.getByText("Đã lưu · phiên bản 1", { exact: true })).toBeVisible();
  await page.getByLabel("Tiêu đề", { exact: true }).fill("Keep this draft");
  await page.getByRole("button", { name: "English" }).click();
  await switchLanguage(page, "en");
  await expect(page.getByLabel("Title", { exact: true })).toHaveValue("Keep this draft");
  await expect(page.getByText("Unsaved · based on version 1", { exact: true })).toBeVisible();
});

test("English auth localizes backend errors and keeps the project/logout flow working", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  let loggedIn = false;
  let fail = true;
  const user = { id: "11111111-1111-4111-8111-111111111111", displayName: "Learner", email: "learner@example.com" };
  await page.route("**/api/v1/auth/**", route => {
    const path = new URL(route.request().url()).pathname;
    if (path.endsWith("/me")) return route.fulfill(loggedIn ? { json: { user } } : { status: 401, json: { error: { code: "unauthenticated", message: "Authentication required" } } });
    if (path.endsWith("/logout")) { loggedIn = false; return route.fulfill({ json: { message: "Logged out" } }); }
    if (path !== "/api/v1/auth/login" || route.request().method() !== "POST") return route.fallback();
    if (fail) return route.fulfill({ status: 401, json: { error: { code: "invalid_credentials", message: "Server text" } } });
    expect(route.request().postDataJSON()).toEqual({ email: user.email, password: "Infocraft123!" });
    loggedIn = true;
    return route.fulfill({ json: { user } });
  });
  await page.goto("/login");
  await page.getByLabel("Email", { exact: true }).fill(user.email);
  await page.getByLabel("Password", { exact: true }).fill("Infocraft123!");
  await page.getByRole("button", { name: "Log in", exact: true }).click();
  await expect(page.getByRole("region", { name: "Action notifications", exact: true }).getByRole("alert")).toContainText("Incorrect email or password.");
  await expect(page.getByLabel("Email", { exact: true })).toHaveValue(user.email);
  fail = false;
  await page.getByRole("button", { name: "Log in", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Your projects", exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Open account and settings", exact: true }).click();
  await page.getByRole("dialog", { name: "Account & settings", exact: true }).getByRole("button", { name: "Log out", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Welcome back.", exact: true })).toBeVisible();
  await expect(page.locator("html")).toHaveAttribute("lang", "en");
});
