import Link from "next/link";
import { backend } from "@/lib/server";
import { type Price, Prices } from "@/ui/site/prices";

export const metadata = {
  title: "Pricing",
  description: "Monthly plans for Vocabbia, and what each one includes.",
};

export default async function Page() {
  const answer = await backend("/internal/prices").catch(() => undefined);
  const items = answer?.ok ? ((await answer.json()) as { items: Price[] }).items : [];
  return (
    <>
      <h1>Pricing</h1>
      <p className="intro">One price each month. Stop whenever you like.</p>
      {items.length ? (
        <Prices items={items} />
      ) : (
        <p className="note">Prices can’t be shown right now. Please try again in a minute.</p>
      )}
      <h2>How credits work</h2>
      <ul>
        <li>One credit is one character of speech, or one second of transcription.</li>
        <li>Credits arrive every month. What is left over expires when the next month begins.</li>
        <li>You see what something costs before you make it. If it fails, it costs nothing.</li>
        <li>Cloning a voice is free, up to the number your plan includes.</li>
      </ul>
      <h2>Paying</h2>
      <p>
        On this website you pay in rupees through Razorpay. In Telegram you pay with Telegram Stars,
        from any country. The price you see is the whole price: we add nothing at the end.
      </p>
      <p>
        Plans renew every month until you stop them, in the studio or in the bot. You keep what you
        paid for until the month ends. See <Link href="/refunds">refunds and cancelling</Link>.
      </p>
    </>
  );
}
