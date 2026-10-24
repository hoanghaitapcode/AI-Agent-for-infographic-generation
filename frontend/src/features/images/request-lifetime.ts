// Race the deadline as well as aborting transport: injected transports and a
// disconnected browser can ignore AbortSignal and must not hold the UI forever.
export async function boundedImageRequest<T>(timeoutMs: number, work: (signal: AbortSignal) => Promise<T>, parent?: AbortSignal): Promise<T> {
  if (parent?.aborted) throw Object.assign(new Error("Image request stopped"), { code: parent.reason });
  const controller = new AbortController();
  const detach = () => controller.abort(parent?.reason ?? "scope_changed");
  const timer = setTimeout(() => controller.abort("timeout"), timeoutMs);
  let rejectAbort: () => void = () => {};
  const aborted = new Promise<never>((_, reject) => {
    rejectAbort = () => {
      clearTimeout(timer);
      reject(Object.assign(new Error("Image request stopped"), { code: controller.signal.reason }));
    };
    controller.signal.addEventListener("abort", rejectAbort, { once: true });
  });
  parent?.addEventListener("abort", detach, { once: true });
  if (parent?.aborted) detach();
  try {
    controller.signal.throwIfAborted();
    return await Promise.race([work(controller.signal), aborted]);
  } finally {
    clearTimeout(timer);
    parent?.removeEventListener("abort", detach);
    controller.signal.removeEventListener("abort", rejectAbort);
  }
}
