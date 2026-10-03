// Handoff for TV1: cookie transport today, optional CSRF getter when the auth
// contract is delivered. Do not redirect on 401: the editor must keep its draft.
export function createAuthenticatedFetch(
  request: typeof fetch = (...args) => fetch(...args),
  csrfToken?: () => string | undefined,
): typeof fetch {
  return (input, init = {}) => {
    const headers = new Headers(init.headers);
    const method = (init.method ?? "GET").toUpperCase();
    const token = csrfToken?.();
    if (token && !["GET", "HEAD", "OPTIONS"].includes(method)) headers.set("X-CSRF-Token", token);
    return request(input, { ...init, headers, credentials: "same-origin" });
  };
}

export const authenticatedFetch = createAuthenticatedFetch();
