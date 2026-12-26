import { staff } from "@/lib/server";
import { Inbox } from "@/ui/admin/inbox";

export const metadata = { title: "Inbox" };
export default async function Page() {
  await staff();
  return <Inbox />;
}
