import type { ReactNode } from "react";
import { staff } from "@/lib/server";
import { Panel } from "@/ui/admin/frame";

export const metadata = { title: { default: "Admin", template: "%s · Vocabbia admin" } };
export default async function Layout({ children }: { children: ReactNode }) {
  return <Panel me={await staff()}>{children}</Panel>;
}
