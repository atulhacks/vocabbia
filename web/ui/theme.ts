"use server";
import { cookies } from "next/headers";

export type Theme = "system" | "light" | "dark";
const kept = {
  path: "/",
  maxAge: 34_000_000,
  sameSite: "lax",
  secure: process.env.NODE_ENV === "production",
} as const;

/** Light, dark, or whatever the device says. The server draws it, so nothing flashes. */
export async function setTheme(theme: Theme) {
  const jar = await cookies();
  if (theme === "light" || theme === "dark") jar.set("theme", theme, kept);
  else jar.delete("theme");
}

/** Whether the menu shows only its icons. */
export async function setMenu(narrow: boolean) {
  const jar = await cookies();
  if (narrow) jar.set("menu", "narrow", kept);
  else jar.delete("menu");
}
