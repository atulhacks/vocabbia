import { person } from "@/lib/server";
import { Plan } from "@/ui/screens/plan";

export const metadata = { title: "Plan" };
export default async function Page() {
  return <Plan email={(await person())?.email ?? ""} />;
}
