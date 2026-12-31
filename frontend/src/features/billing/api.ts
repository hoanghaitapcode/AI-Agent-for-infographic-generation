import { readJsonObject, requestJson } from "@/lib/api/client";

const base = "/api/v1/billing";
const uuid = /^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/i;
function amount(value: unknown, signed = false): number {
  if (typeof value !== "number" || !Number.isSafeInteger(value) || (!signed && value < 0)) throw new TypeError("Invalid amount");
  return value;
}
function string(value: unknown) {
  if (typeof value !== "string" || !value) throw new TypeError("Missing field");
  return value;
}
function time(value: unknown) {
  const ms = Date.parse(string(value));
  if (!Number.isFinite(ms)) throw new TypeError("Invalid timestamp");
  return ms;
}

export type BillingCapability = { paymentEnvironment: "sandbox" | "production"; topupsEnabled: boolean; spendingEnabled: boolean };
export type CreditCharge = { state: "held" | "awaiting_cost" | "captured" | "released"; reservedCredits: number; chargedCredits: number | null };
export function readCharge(value: unknown): CreditCharge {
  const { state, reservedCredits, chargedCredits } = readJsonObject(value);
  if (state !== "held" && state !== "awaiting_cost" && state !== "captured" && state !== "released") throw new TypeError("Invalid charge state");
  const reserved = amount(reservedCredits);
  const charged = chargedCredits === null ? null : amount(chargedCredits);
  if (!reserved || (charged !== null && charged > reserved) || (state === "captured" && charged === null) ||
      (state === "released" && charged !== 0)) throw new TypeError("Invalid charge");
  return { state, reservedCredits: reserved, chargedCredits: charged };
}
export function readCapability(input: unknown): BillingCapability {
  const { paymentEnvironment, topupsEnabled, spendingEnabled } = readJsonObject(input);
  if ((paymentEnvironment !== "sandbox" && paymentEnvironment !== "production") ||
      typeof topupsEnabled !== "boolean" || typeof spendingEnabled !== "boolean") throw new TypeError("Invalid billing capability");
  return { paymentEnvironment, topupsEnabled, spendingEnabled };
}
export function account(signal: AbortSignal) {
  return requestJson(base + "/account", { signal, timeoutMs: 10000 }, value => {
    const a = readJsonObject(value);
    const min = amount(a.minTopupVnd), max = amount(a.maxTopupVnd);
    if (!min || max < min) throw new TypeError("Invalid limits");
    return { ...readCapability(a), available: amount(a.available), held: amount(a.held), min, max };
  });
}
export type Account = Awaited<ReturnType<typeof account>>;

export type QuoteRequest = { operation: "generate" | "edit" | "batch"; projectId: string; artifactId?: string; input: object };
export function isQuoteError(code?: string) {
  return !!code && ["quote_expired", "quote_mismatch", "quote_reused", "quote_required", "insufficient_credits", "pricing_unavailable", "billing_unavailable"].includes(code);
}
export function quote({ operation, projectId, artifactId, input }: QuoteRequest, signal: AbortSignal) {
  return requestJson(base + "/quotes", {
    method: "POST", body: { ...input, operation, projectId, artifactId }, signal, timeoutMs: 15000,
  }, value => {
    const q = readJsonObject(value);
    if (q.projectId !== projectId || q.operation !== operation || !Array.isArray(q.lines) || !q.lines.length ||
        q.lines.length !== q.units || (operation !== "batch" && q.units !== 1)) throw new TypeError("Invalid quote");
    const lines = q.lines.map((item, i) => {
      const line = readJsonObject(item);
      const base = amount(line.baseVnd), edit = amount(line.editSurchargeVnd), prompt = amount(line.promptSurchargeVnd);
      if (line.index !== i + 1 || !base || base + edit + prompt !== amount(line.credits)) throw new TypeError("Invalid quote line");
      return { base, edit, prompt, credits: base + edit + prompt };
    });
    const total = amount(q.totalCredits), expires = time(q.expiresAt);
    if (total !== lines.reduce((sum, line) => sum + line.credits, 0) || expires <= Date.now()) throw new TypeError("Invalid quote total or expiry");
    return { token: string(q.quoteToken), total, lines, expires };
  });
}
export type Quote = Awaited<ReturnType<typeof quote>>;

const statuses = ["pending", "paid", "cancelled", "expired", "review"] as const;
function readOrder(value: unknown) {
  const o = readJsonObject(value);
  const status = statuses.find(s => s === o.status);
  const id = string(o.id);
  if (!uuid.test(id) || !status || !amount(o.amountVnd) || o.credits !== o.amountVnd) throw new TypeError("Invalid order");
  const invoice = string(o.invoiceNumber);
  let transfer: { bank: string; account: string } | undefined;
  if (o.transfer != null) {
    const destination = readJsonObject(o.transfer);
    const bank = string(destination.bank), account = string(destination.account);
    if (status !== "pending" || o.creditedAt != null || !/^IC[A-F0-9]{16}$/.test(invoice) ||
        !/^[a-zA-Z0-9]{2,32}$/.test(bank) || !/^[a-zA-Z0-9]{3,32}$/.test(account)) throw new TypeError("Invalid transfer");
    transfer = { bank, account };
  }
  const expires = time(o.expiresAt);
  // Anchor the server's remaining duration to a monotonic local clock.
  const serverTime = o.serverTime == null ? Date.now() : time(o.serverTime);
  const deadline = performance.now() + (expires - serverTime);
  return { id, status, invoice, transfer, amount: amount(o.amountVnd), created: time(o.createdAt),
    credited: o.creditedAt != null && !!time(o.creditedAt), expires, deadline };
}
export type Order = ReturnType<typeof readOrder>;
export function getOrder(id: string, signal: AbortSignal, refresh = false) {
  if (!uuid.test(id)) throw new TypeError("Invalid order ID");
  return requestJson(base + "/orders/" + id + (refresh ? "/refresh" : ""), {
    method: refresh ? "POST" : "GET", signal, timeoutMs: 10000,
  }, value => {
    const order = readOrder(value);
    if (order.id !== id) throw new TypeError("Unexpected order");
    return order;
  });
}
export type OrderEvent = { order: Order; balance?: Pick<Account, "available" | "held"> };

export function streamOrder(id: string, receive: (event: OrderEvent) => void, disconnected: () => void) {
  if (!uuid.test(id)) throw new TypeError("Invalid order ID");
  const source = new EventSource(base + "/orders/" + id + "/events");
  let closed = false;
  let timeout: ReturnType<typeof setTimeout>;
  function close() {
    if (closed) return;
    closed = true;
    clearTimeout(timeout);
    source.close();
  }
  function fallback() {
    if (closed) return;
    close();
    disconnected();
  }
  function read(event: MessageEvent<string>) {
    if (closed) return;
    let update: OrderEvent;
    try {
      const message = readJsonObject(JSON.parse(event.data));
      const order = readOrder(message.order);
      if (order.id !== id || order.credited !== (event.type === "payment.credited") ||
          (order.credited && order.status !== "paid" && order.status !== "review")) {
        throw new TypeError("Unexpected payment event");
      }
      update = { order };
      if (order.status === "paid" && order.credited && message.availableBalance != null && message.heldBalance != null) {
        update.balance = { available: amount(message.availableBalance), held: amount(message.heldBalance) };
      }
    } catch {
      fallback();
      return;
    }
    clearTimeout(timeout);
    // The server sends a snapshot every 10s, even behind a separate worker.
    timeout = setTimeout(fallback, 16000);
    receive(update);
  }
  source.addEventListener("payment.status", read);
  source.addEventListener("payment.credited", read);
  source.addEventListener("error", fallback);
  timeout = setTimeout(fallback, 3000);
  return close;
}

function readEntry(value: unknown) {
  const entry = readJsonObject(value);
  const kind = (["grant","hold","capture","release"] as const).find(k => k === entry.kind);
  if (!kind) throw new TypeError("Unknown transaction");
  const available = amount(entry.deltaAvailable, true);
  const held = amount(entry.deltaHeld, true);
  return { id: string(entry.id), created: time(entry.createdAt), kind,
    // Capture consumes the hold. Only the difference goes back to available.
    change: kind === "capture" ? available + held : available };
}
export function history(type: "orders" | "entries", offset: number, signal: AbortSignal) {
  return requestJson(base + "/" + type + "?limit=10&offset=" + offset, { signal, timeoutMs: 10000 }, value => {
    const page = readJsonObject(value);
    if (!Array.isArray(page.items) || typeof page.hasMore !== "boolean") throw new TypeError("Invalid page");
    return { items: type === "orders" ? page.items.map(readOrder) : page.items.map(readEntry), more: page.hasMore };
  });
}
export type HistoryPage = Awaited<ReturnType<typeof history>>;

const names = ["order_amount", "merchant", "currency", "operation", "order_description", "order_invoice_number",
  "customer_id", "payment_method", "success_url", "error_url", "cancel_url", "lang", "signature"];
export function createOrder(amountVnd: number, idempotencyKey: string, environment: BillingCapability["paymentEnvironment"], signal: AbortSignal) {
  return requestJson(base + "/orders", { method: "POST", body: { amountVnd, idempotencyKey }, signal, timeoutMs: 15000 }, value => {
    const response = readJsonObject(value);
    const order = readOrder(response.order);
    if (order.amount !== amountVnd) throw new TypeError("Unexpected order amount");
    if (response.checkout === null) return { order, checkout: null };
    if (order.transfer) throw new TypeError("Ambiguous payment instructions");
    const form = readJsonObject(response.checkout);
    const action = environment === "sandbox" ? "https://pay-sandbox.sepay.vn/v1/checkout/init" : "https://pay.sepay.vn/v1/checkout/init";
    if (order.status !== "pending" || form.method !== "POST" || form.action !== action ||
        !Array.isArray(form.fields) || form.fields.length !== names.length) throw new TypeError("Invalid checkout");
    const fields = form.fields.map((item, i) => {
      const field = readJsonObject(item);
      if (field.name !== names[i]) throw new TypeError("Unexpected checkout field");
      return { name: names[i], value: string(field.value) };
    });
    const values = Object.fromEntries(fields.map(f => [f.name, f.value]));
    if (values.order_amount !== String(amountVnd) || values.order_invoice_number !== order.invoice ||
        values.currency !== "VND" || values.payment_method !== "BANK_TRANSFER") throw new TypeError("Mismatched checkout");
    return { order, checkout: { action, fields } };
  });
}
export type Checkout = NonNullable<Awaited<ReturnType<typeof createOrder>>["checkout"]>;
