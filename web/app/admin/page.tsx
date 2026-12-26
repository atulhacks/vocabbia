import { staff } from "@/lib/server";
import { Overview } from "@/ui/admin/overview";

export const metadata = { title: "Overview" };
export default async function Page() {
  await staff();
  return <Overview />;
}
