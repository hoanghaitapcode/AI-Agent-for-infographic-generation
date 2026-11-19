import { sessionIdentity } from "@/features/auth/session-identity";
import { createTimedRequest } from "./request";

/** Bounded, session-scoped reads. Component unmounts do not cancel shared reads. */
export class SessionReadCache<T> {
  private entries = new Map<unknown, { value?: T; expires: number; pending?: Promise<T>; cancel?: () => void }>();

  constructor(private ttlMs: number, private maxEntries = 64) {
    let epoch = sessionIdentity.getSnapshot().epoch;
    sessionIdentity.subscribe(() => {
      const next = sessionIdentity.getSnapshot().epoch;
      if (next !== epoch) { epoch = next; this.clear(); }
    });
  }

  clear() {
    for (const entry of this.entries.values()) entry.cancel?.();
    this.entries.clear();
  }

  delete(key: unknown) {
    this.entries.get(key)?.cancel?.();
    this.entries.delete(key);
  }

  read(key: unknown, load: (signal: AbortSignal) => Promise<T>): Promise<T> {
    const cached = this.entries.get(key);
    if (cached?.pending) return cached.pending;
    if (cached && cached.expires > Date.now()) {
      this.entries.delete(key); this.entries.set(key, cached);
      return Promise.resolve(cached.value!);
    }
    const request = createTimedRequest();
    const entry: { value?: T; expires: number; pending?: Promise<T>; cancel?: () => void } = {
      expires: 0, cancel: request.cancel,
    };
    let pending: Promise<T>;
    try { pending = load(request.signal); } catch (error) { pending = Promise.reject(error); }
    entry.pending = pending.then(value => {
      request.signal.throwIfAborted();
      if (this.entries.get(key) === entry) {
        entry.value = value; entry.expires = Date.now() + this.ttlMs;
        entry.pending = undefined; entry.cancel = undefined;
      }
      return value;
    }).catch(error => {
      if (this.entries.get(key) === entry) this.entries.delete(key);
      throw error;
    }).finally(request.finish);
    this.entries.delete(key); this.entries.set(key, entry);
    while (this.entries.size > this.maxEntries) this.delete(this.entries.keys().next().value);
    return entry.pending;
  }
}
