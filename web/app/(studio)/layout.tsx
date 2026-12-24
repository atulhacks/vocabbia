import { redirect } from "next/navigation";
import type { ReactNode } from "react";
import { person } from "@/lib/server";
import { Studio } from "@/ui/studio";

export default async function Layout({ children }: { children: ReactNode }) {
  const who = await person();
  if (!who) redirect("/sign-in");
  return <Studio owner={who.workspace_id}>{children}</Studio>;
}
