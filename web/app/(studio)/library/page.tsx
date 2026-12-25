import { member } from "@/lib/server";
import { Library } from "@/ui/screens/library";

export const metadata = { title: "Library" };
export default async function Page() {
  await member();
  return <Library />;
}
