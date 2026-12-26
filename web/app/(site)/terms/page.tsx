import Link from "next/link";
import { business, CHANGED } from "@/lib/business";

export const metadata = { title: "Terms", description: "The rules for using Vocabbia." };

export default function Page() {
  const us = business();
  return (
    <>
      <h1>Terms</h1>
      <p className="intro">
        The rules for using Vocabbia, on this website, in Telegram and through the API. Last changed
        on {CHANGED}.
      </p>
      <p className="note">
        In short: use your own voice, or one whose owner said yes. Don’t trick or hurt anyone. Pay
        monthly and stop whenever you like.
      </p>
      <h2>1. Who we are</h2>
      <p>
        Vocabbia is a service of {us.name ?? "the people named on our contact page"}
        {us.address && `, ${us.address}`}. “We” means us, and “you” means whoever uses it. By making
        an account or paying, you agree to these terms.
      </p>
      <h2>2. Your account</h2>
      <ul>
        <li>You must be 18 or older.</li>
        <li>
          What happens in your account is up to you. Keep your sign-in and your API keys safe.
        </li>
        <li>One person, one account. Don’t sell yours or hand it on.</li>
      </ul>
      <h2>3. Copying a voice</h2>
      <ul>
        <li>
          You may only copy your own voice, or the voice of an adult who clearly agreed to it and
          knows what you will use it for.
        </li>
        <li>We ask who is speaking and that they agreed, and we keep that as proof.</li>
        <li>
          If the speaker changes their mind, delete the voice. They can also ask us to, and we will.
        </li>
        <li>Sharing a voice with a link needs the speaker’s permission too.</li>
      </ul>
      <h2>4. What you may not make</h2>
      <p>You may not use Vocabbia to:</p>
      <ul>
        <li>pretend to be someone else, or make people believe a real person said something;</li>
        <li>cheat people, ask for money or codes in someone’s voice, or make scam calls;</li>
        <li>make sexual content with anyone’s voice, or any sexual content involving children;</li>
        <li>threaten, bully, or stir up hatred or violence;</li>
        <li>spread false news, or trick voters;</li>
        <li>make false records or evidence, or get past a voice check;</li>
        <li>break the law, or someone’s copyright, privacy or other rights.</li>
      </ul>
      <p>
        You also may not attack the service, get around its limits, or use what it makes to build or
        train a competing voice model.
      </p>
      <h2>5. Say that it is AI</h2>
      <p>
        What Vocabbia makes is artificial speech. When you publish it, tell people so, and don’t
        remove any label or mark that says so. In India and other countries the law asks for this,
        above all when the voice sounds like a real person.
      </p>
      <h2>6. If the rules are broken</h2>
      <p>
        We may remove a voice or a recording, pause or close an account, and keep what we need as
        evidence. Making harmful fakes can be a crime, under India’s Information Technology Act and
        other laws. We tell the police or a victim who was behind it when the law requires it. If
        you think we got it wrong, <Link href="/contact">write to us</Link> and a person looks
        again.
      </p>
      <h2>7. What you make is yours</h2>
      <p>
        Your scripts, recordings and voices stay yours. You let us store and process them so we can
        do what you ask, and for nothing else. You may use the speech you make for work or for fun,
        as long as you follow these terms and hold the rights to the text.
      </p>
      <h2>8. Plans and paying</h2>
      <ul>
        <li>
          Prices are on the <Link href="/pricing">pricing page</Link>. Plans renew every month until
          you stop them.
        </li>
        <li>
          Credits belong to one month. Those left over expire, and can’t be turned into money.
        </li>
        <li>
          If a payment fails, we try again for a few days. If it still fails, the plan closes.
        </li>
        <li>
          If we change a price, we tell you at least 30 days before it applies to you, so you can
          stop first.
        </li>
        <li>
          Refunds follow our <Link href="/refunds">refund rules</Link>.
        </li>
      </ul>
      <h2>9. How the service works</h2>
      <p>
        We work to keep Vocabbia running, but we can’t promise it never stops, or that every word
        sounds right. Listen before you publish. Don’t use it where a mistake could injure someone.
        We keep recordings for 90 days, so download what you want to keep.
      </p>
      <h2>10. If something goes wrong</h2>
      <p>
        If we cause you a loss, we pay back at most what you paid us in the last three months. We
        are not responsible for lost profit, or for what other people do with a recording. None of
        this takes away rights that the law gives you as a consumer.
      </p>
      <h2>11. Ending</h2>
      <p>
        You can stop at any time, and ask us to delete your account. If we ever close Vocabbia, we
        tell you 30 days before and refund the days you paid for and can’t use.
      </p>
      <h2>12. Changes, law and complaints</h2>
      <p>
        If we change these terms in a way that matters, we tell you before it applies. We also
        remind you of them from time to time. Indian law applies.
      </p>
      <p>
        <Link href="/contact">Send complaints</Link> to{" "}
        {us.officer ? `our grievance officer, ${us.officer}` : "our grievance officer"}. We confirm
        them within 48 hours and settle them within seven days. If we can’t agree, the courts where
        we are based in India decide, unless the law lets you choose another.
      </p>
    </>
  );
}
