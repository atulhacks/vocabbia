import type { ReactNode } from "react";
import { member } from "@/lib/server";
import { Studio } from "@/ui/studio";

export default async function Layout({ children }: { children: ReactNode }) {
  const { workspace_id } = await member();
  return <Studio owner={workspace_id}>{children}</Studio>;
}
