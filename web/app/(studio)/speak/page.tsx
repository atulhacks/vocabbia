import { member } from "@/lib/server";
import { Speak } from "@/ui/screens/speak";

export const metadata = { title: "Speak" };
export default async function Page() {
  await member();
  return <Speak />;
}
