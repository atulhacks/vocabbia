import type { ReactNode } from "react";
import { account } from "@/lib/server";
import { Studio } from "@/ui/studio";

export default async function Layout({ children }: { children: ReactNode }) {
  return <Studio account={await account()}>{children}</Studio>;
}
