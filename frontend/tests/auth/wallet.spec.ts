import { expect, test } from "../fixtures";

test("the wallet receives a confirmed top-up through EventSource without a manual check", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const id = "22222222-2222-4222-8222-222222222222";
  const billing = { paymentEnvironment: "production", topupsEnabled: true, spendingEnabled: true };
  const order = { id, invoiceNumber: "ICABCDEF1234567890", amountVnd: 50000, credits: 50000,
    createdAt: new Date(), serverTime: new Date(), expiresAt: new Date(Date.now() + 900000),
    status: "pending", creditedAt: null, transfer: { bank: "MBBank", account: "00123456" } };
  const paid = { ...order, transfer: undefined, status: "paid", creditedAt: new Date() };
  const orders = "/api/v1/billing/orders";
  let send!: () => void;
  const confirmation = new Promise<void>(resolve => { send = resolve; });
  await page.route("https://vietqr.app/**", route => route.fulfill({ contentType: "image/svg+xml", body: '<svg xmlns="http://www.w3.org/2000/svg"/>' }));
  await page.route("**/api/v1/**", async route => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    if (path.endsWith("/auth/me")) return route.fulfill({ json: { user: { id, email: "test@example.com", displayName: "Test" } } });
    if (path.endsWith("/capabilities")) return route.fulfill({ json: { providerMode: "real", billing } });
    if (path.endsWith("/projects")) return route.fulfill({ json: { items: [], limit: 12, offset: 0 } });
    if (path.endsWith("/billing/entries")) return route.fulfill({ json: { items: [], hasMore: false } });
    if (path.endsWith("/billing/account")) return route.fulfill({ json: { ...billing, available: 1100, held: 0, minTopupVnd: 10000, maxTopupVnd: 5000000 } });
    if (path === orders && request.method() === "POST") return route.fulfill({ json: { order, checkout: null } });
    if (path === orders + "/" + id + "/events") {
      expect(request.resourceType()).toBe("eventsource");
      await confirmation;
      const data = JSON.stringify({ order: paid, availableBalance: 51100, heldBalance: 0 });
      return route.fulfill({ contentType: "text/event-stream", body: "event: payment.credited\ndata: " + data + "\n\n" });
    }
    return route.fallback();
  });
  await page.goto("/projects");
  await page.getByRole("button", { name: "Credit wallet, 1,100 credit" }).click();
  await page.getByRole("button", { name: /Create top-up/ }).click();
  await expect(page.getByRole("img", { name: /VietQR/ })).toBeVisible();
  send();
  await expect(page.getByText("Credited", { exact: true })).toBeVisible();
  await expect(page.getByRole("dialog").getByText("51,100 credit", { exact: true })).toBeVisible();
  await expect(page.getByLabel("Credit wallet, 51,100 credit", { exact: true })).toBeVisible();
  await expect(page.getByRole("img", { name: /VietQR/ })).toHaveCount(0);
});
