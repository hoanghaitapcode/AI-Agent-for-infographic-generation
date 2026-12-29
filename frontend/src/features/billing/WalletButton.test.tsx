import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { renderWithI18n } from "@/i18n/testing";
import { sessionIdentity } from "@/features/auth/session-identity";
import { WalletButton } from "./WalletButton";
import { OrderStatus } from "./OrderStatus";

const id = "22222222-2222-4222-8222-222222222222";
const billing = { paymentEnvironment: "sandbox", topupsEnabled: true, spendingEnabled: true };
const pending = { id, status: "pending", amountVnd: 50000, credits: 50000, invoiceNumber: "IC123",
  createdAt: new Date(), expiresAt: new Date(Date.now()+900000), creditedAt: null };
afterEach(() => { cleanup(); vi.unstubAllGlobals(); sessionIdentity.end(); });

it("bounds top-ups using the account and retries an uncertain order with its original key", async () => {
  sessionIdentity.begin(id);
  const attempts: object[] = [];
  vi.stubGlobal("fetch", async (path: string, options: RequestInit) => {
    if (path.endsWith("/capabilities")) return Response.json({ providerMode: "real", billing });
    if (path.endsWith("/account")) return Response.json({ ...billing, available: 400, held: 20, minTopupVnd: 10000, maxTopupVnd: 90000 });
    if (path.endsWith("/orders")) {
      attempts.push(JSON.parse(String(options.body)));
      throw new TypeError("Response lost");
    }
    return Response.json({ items: [], hasMore: false });
  });
  const generate = vi.fn((e: React.FormEvent) => e.preventDefault());
  renderWithI18n(<form onSubmit={generate}><WalletButton /></form>);
  fireEvent.click(await screen.findByRole("button", { name: /400 credit/ }));
  const input = await screen.findByRole("textbox");
  fireEvent.change(input, { target: { value: "9999" } });
  expect(screen.getByRole("button", { name: /Tạo đơn nạp/ })).toHaveProperty("disabled", true);
  fireEvent.change(input, { target: { value: "50000" } });
  fireEvent.click(screen.getByRole("button", { name: /Tạo đơn nạp/ }));
  await screen.findByRole("alert");
  fireEvent.click(screen.getByRole("button", { name: /Tạo đơn nạp/ }));
  await waitFor(() => expect(attempts).toHaveLength(2));
  expect(attempts[0]).toEqual({ idempotencyKey: expect.any(String), amountVnd: 50000 });
  expect(attempts[1]).toEqual(attempts[0]);
  expect(generate).not.toHaveBeenCalled();
});

it("only credits after the order endpoint confirms payment", async () => {
  let order: object = pending;
  vi.stubGlobal("fetch", async () => Response.json(order));
  renderWithI18n(<OrderStatus id={id} />);
  await screen.findByText("Chờ xác nhận");
  expect(screen.queryByText("Đã cộng credit")).toBeNull();
  order = { ...pending, status: "paid", creditedAt: new Date().toISOString() };
  fireEvent.click(screen.getByRole("button", { name: "Kiểm tra lại" }));
  await screen.findByText("Đã cộng credit");
});
