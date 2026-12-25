import { member } from "@/lib/server";
import { Keys } from "@/ui/screens/keys";

export const metadata = { title: "Developers" };
export default async function Page() {
  await member();
  return <Keys />;
}
