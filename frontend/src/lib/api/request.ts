import { REQUEST_TIMEOUT_MS } from "@/lib/constants/generation";

// Requests own their timeout. Effect cleanup ignores obsolete results rather
// than aborting a transport while React is disposing the component.
export function createTimedRequest(timeoutMs = REQUEST_TIMEOUT_MS) {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort("timeout"), timeoutMs);
  return { signal: controller.signal, finish: () => clearTimeout(timer) };
}
