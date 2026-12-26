import Link from "next/link";
import { business, CHANGED } from "@/lib/business";

export const metadata = {
  title: "Privacy",
  description: "What Vocabbia knows about you, why, for how long, and who else sees it.",
};

const KEPT: [string, string, string][] = [
  [
    "Your name, photo and email address or Telegram ID",
    "To sign you in and keep your work yours",
    "Until you delete your account",
  ],
  [
    "The scripts you write and the speech you make",
    "To make it, and show it in your history",
    "Speech for 90 days. Scripts until you remove them, and a day longer",
  ],
  [
    "Recordings you turn into text",
    "To write down what was said",
    "The recording isn’t kept. The text stays until you remove it",
  ],
  [
    "The recording you clone a voice from",
    "To make the voice",
    "30 days. The voice itself until you delete it",
  ],
  [
    "Who agreed to a cloned voice: name, wording, time, internet address, and the spoken yes if there is one",
    "To prove that the speaker agreed",
    "Until you delete your account",
  ],
  [
    "Payments: the amount, date and Razorpay’s or Telegram’s number. We never see your card or UPI details",
    "To open your plan and keep our accounts",
    "As long as tax law asks. Without your name once your account is deleted",
  ],
  [
    "Messages you send us",
    "To answer you, and to act on reports",
    "As long as we need them for that",
  ],
];
const OTHERS: [string, string][] = [
  [
    "Cartesia, in the United States",
    "Makes the speech, voices and transcripts, so it receives your scripts and recordings. Its own terms let it use them to improve its service",
  ],
  ["Render, in Singapore", "Runs our servers and database"],
  ["Cloudflare", "Stores audio files"],
  ["Telegram", "Signs you in, and carries what you send to our bot"],
  ["Razorpay, in India", "Takes payments on the website, and asks for what it needs to do so"],
];

export default function Page() {
  const us = business();
  return (
    <>
      <h1>Privacy</h1>
      <p className="intro">
        What we know about you, why, for how long, and who else sees it. Last changed on {CHANGED}.
      </p>
      <p className="note">
        In short: we keep what we need to run Vocabbia. We don’t sell it, show you ads or follow you
        around the web. You can ask for a copy, or ask us to delete all of it.
      </p>
      <h2>What we keep</h2>
      <div className="wide">
        <table>
          <thead>
            <tr>
              <th scope="col">What</th>
              <th scope="col">Why</th>
              <th scope="col">How long</th>
            </tr>
          </thead>
          <tbody>
            {KEPT.map(([what, why, long]) => (
              <tr key={what}>
                <td>{what}</td>
                <td>{why}</td>
                <td>{long}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <p>
        We also keep short technical logs with internet addresses, to stop abuse and find faults.
        Scripts, keys and audio links stay out of them.
      </p>
      <h2>Who else sees it</h2>
      <p>These companies work for us, and get only what their part needs:</p>
      <ul>
        {OTHERS.map(([who, what]) => (
          <li key={who}>
            <b>{who}.</b> {what}.
          </li>
        ))}
      </ul>
      <p>
        Some of them are outside India, so your data travels there. We also share data when the law
        requires it. Our own team sees who you are and what you paid, but not what you write or
        record.
      </p>
      <h2>Your voice</h2>
      <p>
        A copy of a voice is personal. We make one only when someone tells us the speaker agreed. We
        never offer your voice to other people. Only you can share it, with a link you can take
        back.
      </p>
      <h2>Cookies</h2>
      <p>
        We use one cookie to keep you signed in, one for a few minutes while you sign in, and one to
        remember light or dark. Your browser also keeps the script you are writing. There are no
        cookies for ads or statistics. Razorpay’s payment window uses its own.
      </p>
      <h2>What you can ask for</h2>
      <ul>
        <li>a copy of what we have about you;</li>
        <li>a correction, if something is wrong;</li>
        <li>that we delete your account and everything in it;</li>
        <li>that we stop using something you agreed to before.</li>
      </ul>
      <p>
        <Link href="/contact?about=privacy">Write to us</Link>. We confirm within 48 hours and do it
        within seven days. If you aren’t happy with our answer, you can complain to the Data
        Protection Board of India.
      </p>
      <h2>Children</h2>
      <p>
        Vocabbia is for people of 18 and older. If a child made an account, tell us and we delete
        it.
      </p>
      <h2>Keeping it safe</h2>
      <p>
        Everything travels encrypted. Keys and sign-ins are stored so that even we can’t read them,
        and our database can’t be reached from the internet. If your data ever leaks, we tell you
        and the authorities without delay.
      </p>
      <h2>Who is responsible</h2>
      <p>
        {us.name ?? "The people named on our contact page"}
        {us.address && `, ${us.address}`}
        {us.officer && `. Questions go to ${us.officer}`}. See <Link href="/contact">contact</Link>.
      </p>
    </>
  );
}
