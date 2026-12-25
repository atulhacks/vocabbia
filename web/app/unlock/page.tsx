import { redirect } from "next/navigation";
import { person } from "@/lib/server";
import { BiaStage } from "@/ui/bia";
import { Unlock } from "@/ui/unlock";

export const metadata = { title: "Unlock your studio" };

/** Where someone signed in without a plan waits. Nothing of the studio is here on purpose. */
export default async function Page() {
  const who = await person();
  if (!who) redirect("/sign-in");
  if (who.active) redirect("/speak");
  return (
    <main className="clone min-h-svh">
      <div className="booth">
        <BiaStage near={10.4} aim={1.25} asleep fill={0} />
        <p className="says">
          {who.returning ? "I kept your voices safe." : "Wake me up with your code!"}
        </p>
      </div>
      <div className="clone-steps">
        <h1>{who.returning ? "Your plan has ended" : "Unlock your studio"}</h1>
        <p className="lead">
          {who.returning
            ? "Enter a new access code to open your studio again."
            : "Vocabbia is for members. Enter your access code to open the studio and get your credits."}
        </p>
        <Unlock />
        <form action="/sign-out" method="post" className="row border-line border-t-2 pt-6">
          <p className="mr-auto">Signed in as {who.email ?? who.name}</p>
          <button type="submit" className="btn ghost small">
            Sign out
          </button>
        </form>
      </div>
    </main>
  );
}
