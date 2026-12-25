import Link from "next/link";
import { apiAddress } from "@/lib/server";
import { Block, Code } from "@/ui/docs/code";

export const metadata = { title: "Voices" };

export default async function Page() {
  const at = await apiAddress();
  return (
    <>
      <h1>Voices</h1>
      <p className="intro">Pick from the library, or copy a voice from a short recording.</p>

      <h2>Search</h2>
      <p>
        <code>GET /v1/voices</code> lists the library and your own voices together, by name. Narrow
        it with <code>search</code>, <code>language</code>, <code>accent</code>,{" "}
        <code>country</code>, <code>gender</code>, <code>owner</code> and <code>favourites</code>.
      </p>
      <Block name="One voice">{`{
  "id": "voice_0198c5b2-7f0e-7c11-9f4b-3a1f0a6b2c3d",
  "name": "Asha",
  "tagline": "Friendly guide",
  "description": "Warm and steady, for long stories.",
  "language": "hi",
  "gender": "feminine",
  "owner": "library",
  "country": "IN",
  "accents": [
    { "id": "standard-hindi", "locale": "hi-IN", "native": true },
    { "id": "indian-english", "locale": "en-IN", "native": false }
  ],
  "favourite": false,
  "created_at": "2026-12-24T10:00:00Z"
}`}</Block>
      <p>
        A page has up to 100. When there are more, the answer has <code>next_cursor</code>. Send it
        back as <code>cursor</code> to get the next page.
      </p>
      <p>
        To hear a voice for free, download <code>/v1/voices/VOICE_ID/sample</code>.
      </p>

      <p>
        A voice sounds like a native in each of its <code>accents</code>. To use one, send its{" "}
        <code>locale</code> as <code>language</code> with your speech.
      </p>

      <h2>Copy a voice</h2>
      <p>
        Send 10 to 60 seconds of one person talking, somewhere quiet. WAV, MP3, FLAC and OGG work,
        up to 16 MB. The new voice is ready in a few seconds, and only you can use it.
      </p>
      <p className="note">
        You must have the speaker’s clear permission. They agree to this: “I am the person speaking
        in this recording, or I have their clear permission. I agree to Vocabbia making a copy of
        this voice, and I will not use it to deceive or harm anyone.” Send <code>consent=true</code>{" "}
        only after they said yes. We keep a record of it.
      </p>
      <Code
        label="Copy a voice"
        samples={{
          curl: `curl --fail-with-body "${at}/v1/voices/clone" \\
  -H "Authorization: Bearer $VOCABBIA_KEY" \\
  -F "audio=@recording.wav" \\
  -F "name=Meera" \\
  -F "language=en" \\
  -F "speaker=other_with_permission" \\
  -F "speaker_name=Meera Rao" \\
  -F "consent=true"`,
          js: `import { readFile } from "node:fs/promises";

const form = new FormData();
form.set("audio", new Blob([await readFile("recording.wav")]), "recording.wav");
form.set("name", "Meera");
form.set("language", "en");
form.set("speaker", "other_with_permission");
form.set("speaker_name", "Meera Rao");
form.set("consent", "true");

const answer = await fetch("${at}/v1/voices/clone", {
  method: "POST",
  headers: { Authorization: \`Bearer \${process.env.VOCABBIA_KEY}\` },
  body: form,
});
const voice = await answer.json();
if (!answer.ok) throw new Error(voice.error.message);
console.log(voice.id);`,
          python: `import os, requests

with open("recording.wav", "rb") as recording:
    answer = requests.post(
        "${at}/v1/voices/clone",
        headers={"Authorization": f"Bearer {os.environ['VOCABBIA_KEY']}"},
        files={"audio": recording},
        data={
            "name": "Meera",
            "language": "en",
            "speaker": "other_with_permission",
            "speaker_name": "Meera Rao",
            "consent": "true",
        },
    )
voice = answer.json()
if not answer.ok:
    raise SystemExit(voice["error"]["message"])
print(voice["id"])`,
        }}
      />
      <p>
        Your key needs permission for this. Tick “Let it copy, rename and delete voices” when you
        create one under <Link href="/keys">Developers</Link>.
      </p>
      <p>
        Creator has room for 10 of your own voices, and Studio for 30.{" "}
        <code>DELETE /v1/voices/VOICE_ID</code> makes room.
      </p>

      <h2>Teach your voice an accent</h2>
      <p>
        Your own voice can also sound native in other places. <code>GET /v1/accents</code> lists
        what it can learn, and <code>PUT /v1/voices/VOICE_ID/accents/british</code> teaches it one.
        It stays the same voice, with the same ID. A voice can have ten.
      </p>

      <h2>Share your voice</h2>
      <p>
        <code>PUT /v1/voices/VOICE_ID/share</code> with <code>{`{"agreed": true}`}</code> gives you
        a code. Send it only if the speaker said yes to other people using their voice. Someone else
        adds the voice with <code>POST /v1/shared-voices/CODE</code>, and speaks with it using their
        own credits. They can’t change it or hear what you made. <code>DELETE</code> on the same
        address takes it back from everyone.
      </p>
    </>
  );
}
