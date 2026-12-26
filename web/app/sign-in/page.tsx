import Link from "next/link";
import { redirect } from "next/navigation";
import { person, waysIn } from "@/lib/server";
import { BiaStage } from "@/ui/bia";
import { Icon } from "@/ui/icons";

export const metadata = { title: "Sign in" };

const PROBLEMS: Record<string, string> = {
  again: "That sign-in didn’t finish. Please try again.",
  taken: "This email address already belongs to another account. Please contact support.",
};

export default async function SignIn({ searchParams }: PageProps<"/sign-in">) {
  const who = await person();
  if (who) redirect(who.active ? "/speak" : "/unlock");
  const ways = await waysIn();
  const { problem } = await searchParams;
  const open = ways.telegram_client_id || ways.google_client_id || ways.anyone;
  const wrong = open
    ? PROBLEMS[String(problem)]
    : "Signing in isn’t switched on yet. Please come back soon.";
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
        <div className="row">
          {/* Full page loads on purpose: these leave for another site. */}
          {ways.telegram_client_id && (
            <a href="/sign-in/telegram" className="btn main">
              <Icon name="send" />
              Continue with Telegram
            </a>
          )}
          {ways.google_client_id && (
            <a href="/sign-in/google" className="btn ghost">
              Continue with Google
            </a>
          )}
        </div>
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
          We only use your name, photo and account to keep your voices yours. We never see your
          password or your chats.
        </p>
        <p className="hint">
          By signing in you say that you are 18 or older, and you agree to our{" "}
          <Link href="/terms" className="underline">
            terms
          </Link>{" "}
          and{" "}
          <Link href="/privacy" className="underline">
            privacy rules
          </Link>
          .
        </p>
      </div>
    </main>
  );
}
