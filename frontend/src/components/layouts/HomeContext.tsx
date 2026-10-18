"use client";

import { createContext, useContext } from "react";
import type { HomeContextValue } from "./types";

export const HomeContext = createContext<HomeContextValue | null>(null);

export function useHomeContext() {
  const context = useContext(HomeContext);
  if (!context) throw new Error("Workspace pages must be rendered inside HomeLayout");
  return context;
}
