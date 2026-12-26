import Link from "next/link";
import { business } from "@/lib/business";

export const metadata = {
  title: "About",
  description: "Vocabbia turns text into speech, in many languages and in your own voice.",
};

export default function Page() {
  const { name } = business();
  return (
    <>
      <h1>About Vocabbia</h1>
      <p className="intro">
        Vocabbia turns text into speech. You can use one of our voices, or record ten seconds and
        use your own.
      </p>
      <p>
        People use it to read stories aloud, make videos, answer customers, and hear a text in their
        own language. It works on this website, in Telegram, and inside other apps through our API.
      </p>
      <h2>What you can do</h2>
      <ul>
        <li>Turn text into speech in Hindi, English and many other languages.</li>
        <li>Clone your own voice, or someone’s who said yes.</li>
        <li>Turn a recording into text, with subtitles.</li>
        <li>Teach it how to say names and brands.</li>
      </ul>
      <h2>What we stand for</h2>
      <p>
        A voice belongs to the person who speaks with it. Nobody may copy one here without
        permission, and we keep a record of who agreed. If you think a voice was copied without
        permission, <Link href="/report">tell us</Link> and we act on it.
      </p>
      <h2>Who we are</h2>
      <p>
        Vocabbia is made in India{name && ` by ${name}`}. We are small, and we read every message.{" "}
        <Link href="/contact">Write to us</Link>.
      </p>
    </>
  );
}
