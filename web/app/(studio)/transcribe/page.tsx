import { member } from "@/lib/server";
import { Transcribe } from "@/ui/screens/transcribe";

export const metadata = { title: "Transcribe" };
export default async function Page() {
  await member();
  return <Transcribe />;
}
