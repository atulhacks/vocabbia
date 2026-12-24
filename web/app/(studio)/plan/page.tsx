import { person } from "@/lib/server";
import { Plan } from "@/ui/screens/plan";

export const metadata = { title: "Plan" };
export default async function Page() {
  const who = await person();
  return <Plan name={who?.email ?? who?.name ?? ""} />;
}
