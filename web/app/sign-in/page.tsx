import { redirect } from "next/navigation";
import { person, waysIn } from "@/lib/server";
import { BiaStage } from "@/ui/bia";
import { Icon } from "@/ui/icons";

export const metadata = { title: "Sign in" };

const PROBLEMS: Record<string, string> = {
  again: "That sign-in didn’t finish. Please try again.",
  taken: "This email address already belongs to another account. Please contact support.",
  setup: "Signing in isn’t switched on yet. Please come back soon.",
};

export default async function SignIn({ searchParams }: PageProps<"/sign-in">) {
  if (await person()) redirect("/speak");
  const ways = await waysIn();
  const { problem } = await searchParams;
  const wrong = ways.google_client_id || ways.anyone ? PROBLEMS[String(problem)] : PROBLEMS.setup;
  return (
    <main className="clone min-h-svh">
      <div className="booth">
        <BiaStage near={10.4} aim={1.25} />
        <p className="says">Hello! Come on in.</p>
      </div>
      <div className="clone-steps">
        <h1>Sign in to Vocabbia</h1>
        <p className="lead">New here? The same button makes your account.</p>
        {wrong && (
          <p role="alert" className="state bad">
            <Icon name="warn" />
            {wrong}
          </p>
        )}
        {ways.google_client_id && (
          // A full page load on purpose: it leaves for Google.
          <a href="/sign-in/google" className="btn dark justify-self-start">
            Continue with Google
          </a>
        )}
        {ways.anyone && (
          <form action="/sign-in/anyone" method="post" className="grid max-w-[420px] gap-3">
            <label className="knob">
              <span className="label">Email, on this computer only</span>
              <input
                className="field"
                type="email"
                name="email"
                defaultValue="maker@example.com"
                required
              />
            </label>
            <button type="submit" className="btn main justify-self-start">
              Sign in for testing
            </button>
          </form>
        )}
        <p className="hint">
          We use your name and email address to keep your voices yours, and nothing else.
        </p>
      </div>
    </main>
  );
}
