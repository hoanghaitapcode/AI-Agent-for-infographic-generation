"use client";

import { useState, useEffect, useCallback } from "react";
import type { User, LoginCredentials, RegisterCredentials } from "../types";
import { getMe, login as apiLogin, register as apiRegister, logout as apiLogout } from "../api";
import { APIError } from "@/lib/api/client";

export function useAuth() {
  const [user, setUser] = useState<User | null>(null);
  const [isLoading, setIsLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let ignore = false;
    getMe()
      .then((currentUser) => {
        if (!ignore) {
          setUser(currentUser);
          setIsLoading(false);
        }
      })
      .catch((err) => {
        if (!ignore) {
          if (err instanceof APIError && err.status === 401) {
            setUser(null);
          }
          setIsLoading(false);
        }
      });

    return () => {
      ignore = true;
    };
  }, []);

  const refreshUser = useCallback(async () => {
    setIsLoading(true);
    setError(null);
    try {
      const currentUser = await getMe();
      setUser(currentUser);
      return currentUser;
    } catch (err) {
      if (err instanceof APIError && err.status === 401) {
        setUser(null);
      }
      return null;
    } finally {
      setIsLoading(false);
    }
  }, []);

  const login = async (credentials: LoginCredentials) => {
    setIsLoading(true);
    setError(null);
    try {
      const loggedUser = await apiLogin(credentials);
      setUser(loggedUser);
      return loggedUser;
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : "Đăng nhập thất bại";
      setError(msg);
      throw err;
    } finally {
      setIsLoading(false);
    }
  };

  const register = async (credentials: RegisterCredentials) => {
    setIsLoading(true);
    setError(null);
    try {
      const registeredUser = await apiRegister(credentials);
      setUser(registeredUser);
      return registeredUser;
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : "Đăng ký thất bại";
      setError(msg);
      throw err;
    } finally {
      setIsLoading(false);
    }
  };

  const logout = async () => {
    setIsLoading(true);
    try {
      await apiLogout();
      setUser(null);
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : "Đăng xuất thất bại";
      setError(msg);
      throw err;
    } finally {
      setIsLoading(false);
    }
  };

  return {
    user,
    isLoading,
    error,
    login,
    register,
    logout,
    refreshUser,
  };
}
