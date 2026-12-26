import { staff } from "@/lib/server";
import { Payments } from "@/ui/admin/payments";

export const metadata = { title: "Payments" };
export default async function Page() {
  await staff();
  return <Payments />;
}
