import { member } from "@/lib/server";
import { Voices } from "@/ui/screens/voices";

export const metadata = { title: "Voices" };
export default async function Page() {
  await member();
  return <Voices />;
}
