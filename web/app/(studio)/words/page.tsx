import { member } from "@/lib/server";
import { Words } from "@/ui/screens/words";

export const metadata = { title: "Pronunciation" };
export default async function Page() {
  await member();
  return <Words />;
}
