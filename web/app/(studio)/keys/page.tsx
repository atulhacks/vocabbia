import { member } from "@/lib/server";
import { Keys } from "@/ui/screens/keys";

export const metadata = { title: "API keys" };
export default async function Page() {
  await member();
  return <Keys />;
}
