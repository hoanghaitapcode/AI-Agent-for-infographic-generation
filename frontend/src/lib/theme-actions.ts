"use server";

import { cookies } from "next/headers";

export async function setTheme(value: string) {
  if (value !== "light" && value !== "dark") {
    throw new Error("Unsupported theme");
  }
  (await cookies()).set("infocraft_theme", value, {
    path: "/",
    maxAge: 60 * 60 * 24 * 365,
    sameSite: "lax",
    httpOnly: true,
    secure: process.env.NODE_ENV === "production",
  });
}
