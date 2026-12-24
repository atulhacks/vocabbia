import { cookies } from "next/headers";
import { backend, fromUs, go, refuse, SESSION, sessionToken } from "@/lib/server";

export async function POST(request: Request) {
  if (!fromUs(request)) return refuse();
  const session = await sessionToken();
  if (session) await backend("/internal/session", { method: "DELETE", session });
  (await cookies()).delete(SESSION);
  const home = go("/");
  home.headers.set("Clear-Site-Data", '"cache", "storage"'); // Drafts too, on a shared computer.
  return home;
}
