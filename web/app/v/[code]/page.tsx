import Link from "next/link";
import { redirect } from "next/navigation";
import { languageName } from "@/lib/languages";
import { backend, person, sessionToken } from "@/lib/server";
import { BiaStage } from "@/ui/bia";
import { TakeVoice } from "@/ui/take";

export const metadata = { title: "A voice for you" };

/** Where a link to someone's voice leads. */
export default async function Page({ params }: PageProps<"/v/[code]">) {
  const { code } = await params;
  const who = await person();
  if (who && !who.active) redirect("/unlock");
  const session = await sessionToken();
  const answer =
    who && session
      ? await backend(`/v1/shared-voices/${encodeURIComponent(code)}`, { session })
      : undefined;
  if (answer && !answer.ok && answer.status !== 404)
    throw new Error(`The API answered ${answer.status}`);
  const offer = answer?.ok
    ? ((await answer.json()) as { name: string; language: string; by: string })
    : undefined;
  return (
    <main className="clone min-h-svh">
      <div className="booth">
        <BiaStage near={10.4} aim={1.25} />
        <p className="says">{answer && !offer ? "Hmm, it’s gone." : "A present for you!"}</p>
      </div>
      <div className="clone-steps">
        {!who ? (
          <>
            <h1>Someone shared a voice with you</h1>
            <p className="lead">
              Sign in and open this link again. The voice is then added to yours.
            </p>
            <Link href="/sign-in" className="btn main justify-self-start">
              Sign in
            </Link>
          </>
        ) : offer ? (
          <>
            <h1>{offer.name}</h1>
            <p className="lead">
              {offer.by} shared this voice with you. It speaks {languageName(offer.language)}. Add
              it to your voices and use it with your own credits.
            </p>
            <TakeVoice code={code} />
          </>
        ) : (
          <>
            <h1>This link doesn’t work any more</h1>
            <p className="lead">Its owner may have taken the voice back. Ask them for a new one.</p>
            <Link href="/voices" className="btn main justify-self-start">
              Open your voices
            </Link>
          </>
        )}
      </div>
    </main>
  );
}
