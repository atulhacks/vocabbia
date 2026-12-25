import { member } from "@/lib/server";
import { Welcome } from "@/ui/screens/welcome";

export const metadata = { title: "Welcome" };
export default async function Page() {
  await member();
  return <Welcome />;
}
