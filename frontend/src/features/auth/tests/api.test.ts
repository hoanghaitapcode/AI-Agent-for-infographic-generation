import { describe, it, expect, vi, beforeEach } from "vitest";
import { login, register, getMe, logout } from "../api";

describe("features/auth api", () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  it("login calls /api/v1/auth/login and returns user", async () => {
    const mockUser = { id: "u-123", email: "test@example.com", displayName: "Tester" };
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce({
      ok: true,
      status: 200,
      json: async () => ({ message: "Success", user: mockUser }),
    } as Response);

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
    } as Response);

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
