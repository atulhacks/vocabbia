import { staff } from "@/lib/server";
import { Activity } from "@/ui/admin/activity";

export const metadata = { title: "Activity" };
export default async function Page() {
  await staff();
  return <Activity />;
}
