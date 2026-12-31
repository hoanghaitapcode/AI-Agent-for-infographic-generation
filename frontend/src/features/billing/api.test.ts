import { afterEach, expect, it, vi } from "vitest";
import { createOrder, history, quote } from "./api";

afterEach(() => vi.unstubAllGlobals());
const id = "ca572766-635a-483a-b2fb-3431ff0287bc";
const signal = new AbortController().signal;
const expiresAt = new Date(Date.now() + 60000).toISOString();
const reply = (data: unknown) => vi.stubGlobal("fetch", vi.fn(async () => Response.json(data)));

it("quotes a flat scoped edit input and verifies the server's totals", async () => {
  const input = { prompt: "Blue", sourceAssetId: id };
  const request = { operation: "edit" as const, projectId: id, artifactId: id, input };
  const response = { operation: "edit", projectId: id, units: 1, quoteToken: "signed", totalCredits: 47, expiresAt,
    lines: [{ index: 1, baseVnd: 25, editSurchargeVnd: 20, promptSurchargeVnd: 2, credits: 47 }] };
  reply(response);
  expect(await quote(request, signal)).toMatchObject({ total: 47, token: "signed" });
  expect(JSON.parse(String(vi.mocked(fetch).mock.calls[0][1]?.body))).toEqual({ operation: "edit", projectId: id, artifactId: id, ...input });
  for (const patch of [{ totalCredits: 46 }, { projectId: "other" }, { expiresAt: "2020-01-01" }]) {
    reply({ ...response, ...patch });
    await expect(quote(request, signal)).rejects.toThrow();
  }
});

it("displays only the settled charge after a partial return", async () => {
  reply({ items: [{ id, kind: "capture", deltaHeld: -500, deltaAvailable: 20, createdAt: expiresAt }], hasMore: false });
  expect(await history("entries", 0, signal)).toMatchObject({ items: [{ change: -480 }] });
});

it("keeps all signed fields ordered and refuses a different gateway or amount", async () => {
  const order = { id, amountVnd: 10000, credits: 10000, invoiceNumber: "IC01", status: "pending", createdAt: expiresAt, expiresAt };
  const fields = Object.entries({ order_amount: "10000", merchant: "a", currency: "VND", operation: "PURCHASE",
    order_description: "test", order_invoice_number: "IC01", customer_id: "c", payment_method: "BANK_TRANSFER",
    success_url: "ok", error_url: "error", cancel_url: "cancel", lang: "vi", signature: "sig" }).map(([name, value]) => ({ name, value }));
  const checkout = { method: "POST", action: "https://pay-sandbox.sepay.vn/v1/checkout/init", fields };
  reply({ order, checkout });
  expect((await createOrder(10000, id, "sandbox", signal)).checkout).toMatchObject({ fields });
  await expect(createOrder(20000, id, "sandbox", signal)).rejects.toThrow();
  await expect(createOrder(10000, id, "production", signal)).rejects.toThrow();
  const live = { ...checkout, action: "https://pay.sepay.vn/v1/checkout/init" };
  reply({ order, checkout: live });
  expect((await createOrder(10000, id, "production", signal)).checkout).toMatchObject({ action: live.action, fields });
  await expect(createOrder(10000, id, "sandbox", signal)).rejects.toThrow();
  reply({ order, checkout: { ...checkout, action: "https://example.org" } });
  await expect(createOrder(10000, id, "sandbox", signal)).rejects.toThrow();
});
