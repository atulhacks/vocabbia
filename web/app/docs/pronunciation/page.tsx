import Link from "next/link";
import { apiAddress } from "@/lib/server";
import { Code } from "@/ui/docs/code";

export const metadata = { title: "Pronunciation" };

export default async function Page() {
  const at = await apiAddress();
  return (
    <>
      <h1>Pronunciation</h1>
      <p className="intro">Teach your voices how to say names and brands.</p>
      <p>
        Save a word once, and all your speech says it right from then on: through the API, in the{" "}
        <Link href="/words">studio</Link> and in Telegram. It is free, and there is room for 200
        words.
      </p>
      <Code
        label="Teach a word"
        samples={{
          curl: `curl --fail-with-body -X PUT "${at}/v1/words" \\
  -H "Authorization: Bearer $VOCABBIA_KEY" \\
  -H "Content-Type: application/json" \\
  -d '{"words": [{"text": "Nguyen", "say": "win"}]}'`,
          js: `const answer = await fetch("${at}/v1/words", {
  method: "PUT",
  headers: {
    Authorization: \`Bearer \${process.env.VOCABBIA_KEY}\`,
    "Content-Type": "application/json",
  },
  body: JSON.stringify({ words: [{ text: "Nguyen", say: "win" }] }),
});
const all = await answer.json();
if (!answer.ok) throw new Error(all.error.message);
console.log(all.items);`,
          python: `import os, requests

answer = requests.put(
    "${at}/v1/words",
    headers={"Authorization": f"Bearer {os.environ['VOCABBIA_KEY']}"},
    json={"words": [{"text": "Nguyen", "say": "win"}]},
)
if not answer.ok:
    raise SystemExit(answer.json()["error"]["message"])
print(answer.json()["items"])`,
        }}
      />
      <p>
        Your key needs permission for this. Tick “Let it copy, rename and delete voices” when you
        create one under <Link href="/keys">Developers</Link>.
      </p>

      <h2>How to write a sound</h2>
      <ul>
        <li>
          The way it sounds, with the loud part in capitals: <code>vo-KAB-ia</code>.
        </li>
        <li>
          Or, for English and Spanish, its sounds in the phonetic alphabet:{" "}
          <code>{"<<ˈ|b|aɪ|u>>"}</code>.
        </li>
        <li>Capital letters in the word itself don’t matter.</li>
      </ul>

      <h2>See and forget</h2>
      <p>
        <code>GET /v1/words</code> lists them, and <code>DELETE /v1/words?text=Nguyen</code> forgets
        one. To leave them all out of a single request, send <code>{`"use_words": false`}</code>{" "}
        with your speech.
      </p>
    </>
  );
}
