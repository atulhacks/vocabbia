import { staff } from "@/lib/server";
import { Codes } from "@/ui/admin/codes";

export const metadata = { title: "Access codes" };
export default async function Page() {
  await staff();
  return <Codes />;
}
