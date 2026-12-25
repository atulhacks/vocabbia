import { account } from "@/lib/server";
import { Settings } from "@/ui/screens/settings";

export const metadata = { title: "Settings" };
export default async function Page() {
  return <Settings account={await account()} />;
}
