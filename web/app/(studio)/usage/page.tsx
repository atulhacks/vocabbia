import { member } from "@/lib/server";
import { Usage } from "@/ui/screens/usage";

export const metadata = { title: "Usage" };
export default async function Page() {
  await member();
  return <Usage />;
}
