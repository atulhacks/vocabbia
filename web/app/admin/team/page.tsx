import { staff } from "@/lib/server";
import { Team } from "@/ui/admin/team";

export const metadata = { title: "Team" };
export default async function Page() {
  await staff();
  return <Team />;
}
