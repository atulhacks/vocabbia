import { staff } from "@/lib/server";
import { One } from "@/ui/admin/customer";

export const metadata = { title: "Customer" };
export default async function Page({ params }: PageProps<"/admin/customers/[id]">) {
  await staff();
  return <One id={(await params).id} />;
}
