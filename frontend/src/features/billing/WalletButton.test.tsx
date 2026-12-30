import { act, cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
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

it("shows the bank QR in the wallet and waits for the backend before refreshing credit", async () => {
  sessionIdentity.begin(id);
  const order = { ...pending, invoiceNumber: "ICABCDEF1234567890", transfer: { bank: "ACB", account: "00123456" } };
  const live = { ...billing, paymentEnvironment: "production" };
  let paid = false;
  vi.stubGlobal("fetch", async (path: string, opts: RequestInit) => {
    if (path.endsWith("/capabilities")) return Response.json({ providerMode: "real", billing: live });
    if (path.endsWith("/account")) return Response.json({ ...live, available: paid ? 51100 : 1100, held: 0, minTopupVnd: 10000, maxTopupVnd: 90000 });
    if (path.endsWith("/orders")) return Response.json({ order, checkout: null });
    if (path.endsWith("/refresh") && opts.method === "POST") paid = true;
    if (path.includes("/orders/" + id)) return Response.json(paid ? { ...order, transfer: undefined, status: "paid", creditedAt: new Date() } : order);
    return Response.json({ items: [], hasMore: false });
  });
  renderWithI18n(<WalletButton topup />);
  fireEvent.click(await screen.findByRole("button", { name: "Nạp credit" }));
  fireEvent.click(await screen.findByRole("button", { name: /Tạo đơn nạp/ }));
  const qr = await screen.findByRole("img", { name: /VietQR/ });
  const url = new URL(qr.getAttribute("src")!);
  expect(url.origin).toEqual("https://vietqr.app");
  expect(Object.fromEntries(url.searchParams)).toMatchObject({ acc: "00123456", bank: "ACB", amount: "50000", des: order.invoiceNumber });
  expect(document.querySelector("form[target='_blank']")).toBeNull();
  expect(screen.queryByText("Đã cộng credit")).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: /đã chuyển khoản/i }));
  await screen.findByText("Đã cộng credit");
  expect(screen.queryByRole("img", { name: /VietQR/ })).toBeNull();
  await screen.findByText("51.100 credit");
});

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

it("reopens pending transfers without double polling and removes the QR when it expires", async () => {
  const order = { ...pending, invoiceNumber: "ICFFEE1111FFEE1111", transfer: { bank: "ACB", account: "00123456" },
    expiresAt: new Date(Date.now() + 60000) };
  const fetchOrder = vi.fn(async () => Response.json(order));
  vi.stubGlobal("fetch", fetchOrder);
  renderWithI18n(<OrderStatus id={id} />);
  await screen.findByRole("img", { name: /VietQR/ });
  expect(fetchOrder).toHaveBeenCalledTimes(1);
  order.expiresAt = new Date(Date.now() - 1);
  fireEvent.click(screen.getByRole("button", { name: /đã chuyển khoản/i }));
  await screen.findByText("Mã QR đã hết hạn");
  expect(screen.queryByRole("img", { name: /VietQR/ })).toBeNull();
});

it.each([-5, 5])("uses the server deadline when the device clock is offset by %i minutes", async offset => {
  const serverTime = new Date(Date.now() - offset * 60000);
  const order = { ...pending, serverTime, invoiceNumber: "ICFFEE1111FFEE1111", transfer: { bank: "ACB", account: "00123456" },
    createdAt: new Date(+serverTime - 840000), expiresAt: new Date(+serverTime + 60000) };
  vi.stubGlobal("fetch", async () => Response.json(order));
  renderWithI18n(<OrderStatus id={id} />);
  await screen.findByText("01:00");
  order.serverTime = order.expiresAt;
  fireEvent.click(screen.getByRole("button", { name: /đã chuyển khoản/i }));
  await screen.findByText("Mã QR đã hết hạn");
  expect(screen.queryByRole("img", { name: /VietQR/ })).toBeNull();
});

class TestStream extends EventTarget {
  static latest?: TestStream;
  close = vi.fn();
  constructor(readonly url: string) {
    super();
    TestStream.latest = this;
  }
  emit(name: string, payload: unknown) {
    this.dispatchEvent(new MessageEvent(name, { data: JSON.stringify(payload) }));
  }
}

const qrOrder = () => ({ ...pending, invoiceNumber: "ICABCDEF1234567890", transfer: { bank: "ACB", account: "00123456" },
  serverTime: new Date(), expiresAt: new Date(Date.now() + 900000) });

async function getStream() {
  await waitFor(() => expect(TestStream.latest?.url).toBe("/api/v1/billing/orders/" + id + "/events"));
  return TestStream.latest!;
}

it("updates the QR and wallet from the committed SSE balance without a click or another lookup", async () => {
  sessionIdentity.begin(id);
  const order = qrOrder();
  TestStream.latest = undefined;
  vi.stubGlobal("EventSource", TestStream);
  const fetchMock = vi.fn(async (path: string) => {
    if (path.endsWith("/capabilities")) return Response.json({ providerMode: "real", billing });
    if (path.endsWith("/account")) return Response.json({ ...billing, available: 1100, held: 0, minTopupVnd: 10000, maxTopupVnd: 90000 });
    if (path.endsWith("/orders")) return Response.json({ order, checkout: null });
    if (path.endsWith("/orders/" + id)) return Response.json(order);
    return Response.json({ items: [], hasMore: false });
  });
  vi.stubGlobal("fetch", fetchMock);
  renderWithI18n(<WalletButton topup />);
  fireEvent.click(await screen.findByRole("button", { name: "Nạp credit" }));
  fireEvent.click(await screen.findByRole("button", { name: /Tạo đơn nạp/ }));
  await screen.findByRole("img", { name: /VietQR/ });
  const stream = await getStream();
  act(() => stream.emit("payment.status", { order }));
  expect(screen.queryByText("Đã cộng credit")).toBeNull();
  const paid = { ...order, transfer: undefined, status: "paid", creditedAt: new Date() };
  act(() => stream.emit("payment.credited", { order: paid, availableBalance: 51100, heldBalance: 0 }));
  await screen.findByText("Đã cộng credit");
  await screen.findByText("51.100 credit");
  expect(screen.queryByRole("img", { name: /VietQR/ })).toBeNull();
  expect(stream.close).toHaveBeenCalled();
  expect(fetchMock.mock.calls.some(([url]) => url.endsWith("/refresh"))).toBe(false);
});

it("falls back to the order API when the event stream disconnects", async () => {
  TestStream.latest = undefined;
  vi.stubGlobal("EventSource", TestStream);
  const order = qrOrder();
  let paid = false;
  vi.stubGlobal("fetch", async () => Response.json(paid ? { ...order, transfer: undefined, status: "paid", creditedAt: new Date() } : order));
  renderWithI18n(<OrderStatus id={id} />);
  const stream = await getStream();
  paid = true;
  act(() => stream.dispatchEvent(new Event("error")));
  await screen.findByText("Đã cộng credit");
  expect(stream.close).toHaveBeenCalled();
});

it("closes the stream on logout and ignores stale credits", async () => {
  TestStream.latest = undefined;
  vi.stubGlobal("EventSource", TestStream);
  sessionIdentity.begin(id);
  const order = qrOrder();
  vi.stubGlobal("fetch", async () => Response.json(order));
  renderWithI18n(<OrderStatus id={id} />);
  const stream = await getStream();
  act(() => sessionIdentity.end());
  expect(stream.close).toHaveBeenCalled();
  act(() => stream.emit("payment.credited", { order: { ...order, transfer: undefined, status: "paid", creditedAt: new Date() } }));
  expect(screen.queryByText("Đã cộng credit")).toBeNull();
});
