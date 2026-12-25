import Link from "next/link";
import { apiAddress } from "@/lib/server";
import { Code } from "@/ui/docs/code";

export const metadata = { title: "Quickstart" };

export default async function Page() {
  const at = await apiAddress();
  return (
    <>
      <h1>Give your app a voice</h1>
      <p className="intro">Send some text, and get speech back. It takes about five minutes.</p>

      <h2>1. Get a key</h2>
      <p>
        You need a Creator or Studio plan. In the studio, open <Link href="/keys">Developers</Link>{" "}
        and create an API key. You see it once, so save it somewhere safe.
      </p>
      <p>
        Put it in an environment variable called <code>VOCABBIA_KEY</code>. Every example here reads
        it from there.
      </p>
      <Code
        label="Save your key"
        samples={{
          curl: `export VOCABBIA_KEY="voc_live_..."`,
          js: `# In your terminal, before you run the examples with Node.js 20 or newer
export VOCABBIA_KEY="voc_live_..."`,
          python: `# In your terminal, before you run the examples
export VOCABBIA_KEY="voc_live_..."
pip install requests`,
        }}
      />
      <p className="note">
        Keep your key on your server. Anyone who has it can spend your credits, so never put it in a
        website or a phone app.
      </p>

      <h2>2. Find a voice</h2>
      <p>This lists three Hindi voices with their IDs. Pick one you like.</p>
      <Code
        label="Find a voice"
        samples={{
          curl: `curl "${at}/v1/voices?language=hi&limit=3" \\
  -H "Authorization: Bearer $VOCABBIA_KEY"`,
          js: `const answer = await fetch("${at}/v1/voices?language=hi&limit=3", {
  headers: { Authorization: \`Bearer \${process.env.VOCABBIA_KEY}\` },
});
const { items } = await answer.json();
for (const voice of items) console.log(voice.id, voice.name);`,
          python: `import os, requests

answer = requests.get(
    "${at}/v1/voices",
    params={"language": "hi", "limit": 3},
    headers={"Authorization": f"Bearer {os.environ['VOCABBIA_KEY']}"},
)
for voice in answer.json()["items"]:
    print(voice["id"], voice["name"])`,
        }}
      />

      <h2>3. Make it speak</h2>
      <p>
        Replace <code>VOICE_ID</code> with an ID from the last step. The answer is the audio itself,
        so save it to a file and play it.
      </p>
      <Code
        label="Make it speak"
        samples={{
          curl: `curl --fail-with-body "${at}/v1/speech" \\
  -H "Authorization: Bearer $VOCABBIA_KEY" \\
  -H "Content-Type: application/json" \\
  -d '{"voice_id": "VOICE_ID", "text": "Namaste! Welcome to Vocabbia."}' \\
  --output hello.mp3`,
          js: `import { writeFile } from "node:fs/promises";

const answer = await fetch("${at}/v1/speech", {
  method: "POST",
  headers: {
    Authorization: \`Bearer \${process.env.VOCABBIA_KEY}\`,
    "Content-Type": "application/json",
  },
  body: JSON.stringify({ voice_id: "VOICE_ID", text: "Namaste! Welcome to Vocabbia." }),
});
if (!answer.ok) throw new Error((await answer.json()).error.message);
await writeFile("hello.mp3", Buffer.from(await answer.arrayBuffer()));`,
          python: `import os, requests

answer = requests.post(
    "${at}/v1/speech",
    headers={"Authorization": f"Bearer {os.environ['VOCABBIA_KEY']}"},
    json={"voice_id": "VOICE_ID", "text": "Namaste! Welcome to Vocabbia."},
)
if not answer.ok:
    raise SystemExit(answer.json()["error"]["message"])
with open("hello.mp3", "wb") as file:
    file.write(answer.content)`,
        }}
      />
      <p>
        That used 29 credits: one for each character. The header <code>X-Credits-Remaining</code>{" "}
        says how many you have left.
      </p>

      <h2>What next?</h2>
      <ul>
        <li>
          <Link href="/docs/speech">Speech</Link>: speed, feelings, and scripts of any length.
        </li>
        <li>
          <Link href="/docs/voices">Voices</Link>: search a thousand voices, or copy your own.
        </li>
        <li>
          <Link href="/docs/webhooks">Webhooks</Link>: hear when a long script is ready.
        </li>
        <li>
          <Link href="/docs/errors">Errors and limits</Link>: what can go wrong, and what to do.
        </li>
      </ul>
    </>
  );
}
