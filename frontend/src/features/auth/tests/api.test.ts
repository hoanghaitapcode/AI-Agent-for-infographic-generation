import { describe, it, expect, vi, beforeEach } from "vitest";
import { login, register, getMe, logout } from "../api";
import { sessionIdentity } from "../session-identity";

describe("features/auth api", () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    sessionIdentity.invalidate();
  });

  it("login calls /api/v1/auth/login and returns user", async () => {
    const mockUser = { id: "u-123", email: "test@example.com", displayName: "Tester" };
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce({
      ok: true,
      status: 200,
      json: async () => ({ message: "Success", user: mockUser }),
    } as Response).mockResolvedValueOnce(Response.json({ user: mockUser }));

    const result = await login({ email: "test@example.com", password: "Password123!" });
    expect(result).toEqual(mockUser);
    expect(globalThis.fetch).toHaveBeenCalledWith(
      expect.stringContaining("/api/v1/auth/login"),
      expect.objectContaining({
        method: "POST",
        credentials: "same-origin",
      })
    );
  });

  it("register calls /api/v1/auth/register and returns user", async () => {
    const mockUser = { id: "u-456", email: "new@example.com", displayName: "Newbie" };
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce({
      ok: true,
      status: 201,
      json: async () => ({ message: "Created", user: mockUser }),
    } as Response).mockResolvedValueOnce(Response.json({ user: mockUser }));

    const result = await register({
      email: "new@example.com",
      password: "Password123!",
      displayName: "Newbie",
    });
    expect(result).toEqual(mockUser);
    expect(globalThis.fetch).toHaveBeenCalledWith(
      expect.stringContaining("/api/v1/auth/register"),
      expect.objectContaining({
        method: "POST",
        credentials: "same-origin",
      })
    );
  });

  it("getMe calls /api/v1/auth/me and returns user", async () => {
    const mockUser = { id: "u-123", email: "test@example.com", displayName: "Tester" };
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce({
      ok: true,
      status: 200,
      json: async () => ({ user: mockUser }),
    } as Response);

    const result = await getMe();
    expect(result).toEqual(mockUser);
    expect(globalThis.fetch).toHaveBeenCalledWith(
      expect.stringContaining("/api/v1/auth/me"),
      expect.objectContaining({
        method: "GET",
        credentials: "same-origin",
      })
    );
  });

  it.each([["login", login], ["register", register]] as const)(
    "%s keeps the cookie-verified account when the old POST body is delayed",
    async (_name, authenticate) => {
      const a = { id: "a", email: "a@example.test", displayName: "A" };
      const b = { id: "b", email: "b@example.test", displayName: "B" };
      const body = Promise.withResolvers<{ user: typeof a }>();
      const reading = Promise.withResolvers<void>();
      const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValueOnce({
        ok: true, status: 200, json: () => { reading.resolve(); return body.promise; },
      } as Response).mockResolvedValueOnce(Response.json({ user: b }))
        .mockResolvedValueOnce(Response.json({ user: b }));

      const pending = authenticate({ email: a.email, password: "Example123!", displayName: a.displayName });
      await reading.promise;
      await expect(getMe()).resolves.toEqual(b);
      const verified = sessionIdentity.getSnapshot();
      body.resolve({ user: a });
      await expect(pending).resolves.toEqual(b);
      expect(sessionIdentity.getSnapshot()).toBe(verified);
      expect(fetchMock).toHaveBeenLastCalledWith(expect.stringContaining("/auth/me"), expect.objectContaining({ method: "GET" }));
    }
  );

  it("ignores a pre-login 401 while checking the newly set session cookie", async () => {
    const user = { id: "a", email: "a@example.test", displayName: "A" };
    const oldCheck = Promise.withResolvers<Response>();
    const newCheck = Promise.withResolvers<Response>();
    const checkingNewCookie = Promise.withResolvers<void>();
    vi.spyOn(globalThis, "fetch").mockReturnValueOnce(oldCheck.promise)
      .mockResolvedValueOnce(Response.json({ user }))
      .mockImplementationOnce(() => { checkingNewCookie.resolve(); return newCheck.promise; });
    const old = expect(getMe()).rejects.toThrow("Session changed");
    const pending = login({ email: user.email, password: "Example123!" });
    await checkingNewCookie.promise;

    oldCheck.resolve(Response.json({ error: { code: "unauthenticated", message: "Expired" } }, { status: 401 }));
    await old;
    newCheck.resolve(Response.json({ user }));
    await expect(pending).resolves.toEqual(user);
    expect(sessionIdentity.getSnapshot().user).toEqual(user);
  });

  it("logout calls /api/v1/auth/logout", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce({
      ok: true,
      status: 200,
      json: async () => ({ message: "Logged out" }),
    } as Response);

    await logout();
    expect(globalThis.fetch).toHaveBeenCalledWith(
      expect.stringContaining("/api/v1/auth/logout"),
      expect.objectContaining({
        method: "POST",
        credentials: "same-origin",
      })
    );
  });

  it("throws error with message on failure", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce({
      ok: false,
      status: 401,
      statusText: "Unauthorized",
      json: async () => ({ error: { code: "invalid_credentials", message: "Email hoặc mật khẩu không chính xác." } }),
    } as Response);

    await expect(login({ email: "wrong@example.com", password: "bad" })).rejects.toThrow(
      "Email hoặc mật khẩu không chính xác."
    );
  });
});
