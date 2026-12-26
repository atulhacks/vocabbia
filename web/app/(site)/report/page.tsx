import Link from "next/link";
import { Letter } from "@/ui/site/letter";

export const metadata = {
  title: "Report a misused voice",
  description:
    "Tell us if a voice was copied without permission, or used to trick or hurt someone.",
};

export default function Page() {
  return (
    <>
      <h1>Report a misused voice</h1>
      <p className="intro">
        Tell us if a voice was copied without permission, or used to trick, shame or hurt someone.
        You don’t need an account.
      </p>
      <Letter misuse />
      <h2>What happens next</h2>
      <ol>
        <li>
          Your report reaches us at once. Sexual recordings and people being impersonated come
          first: we aim to act on those within two hours.
        </li>
        <li>We check who made the voice and whether the speaker agreed.</li>
        <li>
          If the rules were broken, we remove the voice and close the account. We may pass what we
          know to the police when the law asks us to.
        </li>
        <li>We write to you with what we did, within seven days at the latest.</li>
      </ol>
      <p>
        If someone is in danger or being cheated out of money, contact the police first. In India,
        call 1930 for online fraud, or use{" "}
        <a href="https://cybercrime.gov.in" rel="noreferrer">
          cybercrime.gov.in
        </a>
        . The full rules are in our <Link href="/terms">terms</Link>.
      </p>
    </>
  );
}
