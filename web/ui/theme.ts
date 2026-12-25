"use server";
import { cookies } from "next/headers";

/** Light, dark, or whatever the device says. The server draws it, so nothing flashes. */
export async function setTheme(theme: "system" | "light" | "dark") {
  const jar = await cookies();
  if (theme === "light" || theme === "dark")
    jar.set("theme", theme, {
      path: "/",
      maxAge: 34_000_000,
      sameSite: "lax",
      secure: process.env.NODE_ENV === "production",
    });
  else jar.delete("theme");
}
