import { REQUEST_TIMEOUT_MS } from "@/lib/constants/generation";

// Each request owns its deadline; callers may cancel transport when its scope ends.
export function createTimedRequest(timeoutMs = REQUEST_TIMEOUT_MS) {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort("timeout"), timeoutMs);
  return {
    signal: controller.signal,
    finish: () => clearTimeout(timer),
    cancel: (reason = "scope_changed") => { clearTimeout(timer); controller.abort(reason); },
  };
}
