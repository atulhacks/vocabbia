import { staff } from "@/lib/server";
import { Cartesia } from "@/ui/admin/cartesia";

export const metadata = { title: "Cartesia" };
export default async function Page() {
  await staff();
  return <Cartesia />;
}
