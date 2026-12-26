import { staff } from "@/lib/server";
import { Customers } from "@/ui/admin/customers";

export const metadata = { title: "Customers" };
export default async function Page() {
  await staff();
  return <Customers />;
}
