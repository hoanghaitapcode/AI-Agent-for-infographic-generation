import { setupWorker } from "msw/browser";
import { createAuthHandlers } from "./auth";
import type { User } from "@/features/auth/types";

const sessionKey = "infocraft:mock-auth:user";
export const worker = setupWorker(...createAuthHandlers({
  read: () => {
    try {
      const value = JSON.parse(sessionStorage.getItem(sessionKey) || "null");
      return value && typeof value.id === "string" && typeof value.email === "string" && typeof value.displayName === "string" ? value as User : null;
    } catch { return null; }
  },
  write: user => {
    if (user) sessionStorage.setItem(sessionKey, JSON.stringify(user));
    else sessionStorage.removeItem(sessionKey);
  },
}));

let ready: ReturnType<typeof worker.start> | undefined;
export function startMockWorker() {
  return ready ??= worker.start({ onUnhandledRequest: "bypass", quiet: true });
}
