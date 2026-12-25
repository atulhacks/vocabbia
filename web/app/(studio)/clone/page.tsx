import { member } from "@/lib/server";
import { Clone } from "@/ui/screens/clone";

export const metadata = { title: "Copy a voice" };
export default async function Page() {
  await member();
  return <Clone />;
}
