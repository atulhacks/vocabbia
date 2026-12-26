import Link from "next/link";
import { person } from "@/lib/server";
import { HeroStage } from "@/ui/hero";
import { SiteLinks } from "@/ui/site/links";

export default async function Home() {
  const who = await person().catch(() => null); // The front door stays open if the API is resting.
  return (
    <main className="home">
      <HeroStage />
      <div className="flex items-center justify-between py-5">
        <p className="font-logo text-3xl">Vocabbia</p>
        <Link href={who ? "/speak" : "/sign-in"} className="btn small dark">
          {who ? "Open the studio" : "Sign in"}
        </Link>
      </div>
      <div className="home-text">
        <h1>Type anything. Hear it in your voice.</h1>
        <p>
          Talk for ten seconds and Vocabbia learns how you sound. Then it reads whatever you type.
        </p>
        <Link href={who ? "/speak" : "/sign-in"} className="btn dark justify-self-start">
          Open the studio
        </Link>
      </div>
      <SiteLinks />
    </main>
  );
}
