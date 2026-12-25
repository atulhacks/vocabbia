import Link from "next/link";
import { apiAddress } from "@/lib/server";
import { Block, Code } from "@/ui/docs/code";

export const metadata = { title: "Speech" };

export default async function Page() {
  const at = await apiAddress();
  return (
    <>
      <h1>Speech</h1>
      <p className="intro">Two ways to turn text into speech: at once, or as a job.</p>
      <div className="wide">
        <table>
          <thead>
            <tr>
              <th scope="col">Use</th>
              <th scope="col">When</th>
              <th scope="col">You get</th>
            </tr>
          </thead>
          <tbody>
            <tr>
              <td>
                <code>POST /v1/speech</code>
              </td>
              <td>Up to 5,000 characters, and someone is waiting</td>
              <td>The audio, while it is still being made</td>
            </tr>
            <tr>
              <td>
                <code>POST /v1/speech/jobs</code>
              </td>
              <td>Longer scripts, up to your plan’s limit</td>
              <td>A job to check later, or a webhook</td>
            </tr>
          </tbody>
        </table>
      </div>

      <h2>Change how it sounds</h2>
      <p>Both take the same fields. Only the voice and the text are needed.</p>
      <Block name="A request with everything">{`{
  "voice_id": "VOICE_ID",
  "text": "We won! I can't believe it!",
  "language": "en-GB",
  "model": "3.6",
  "format": "wav",
  "speed": 1.1,
  "volume": 1,
  "emotion": "excited",
  "normalize": true,
  "use_words": true
}`}</Block>
      <ul>
        <li>
          <code>language</code>: left out, it is worked out from your text, and Hindi written in
          English letters is recognised too. Set two letters, such as <code>hi</code>, to be sure.
          Add a country, such as <code>en-GB</code>, for an accent that the{" "}
          <Link href="/docs/voices">voice</Link> has.
        </li>
        <li>
          <code>model</code>: <code>3.6</code> is the newest and the most natural, and speaks all 44
          languages. <code>3.5</code> and <code>3</code> sound a little different, and don’t speak
          Odia or Urdu.
        </li>
        <li>
          <code>speed</code>: from 0.6 to 1.5, where 1 is normal.
        </li>
        <li>
          <code>volume</code>: from 0.5 to 2, where 1 is normal.
        </li>
        <li>
          <code>emotion</code>: one of 58, such as happy, calm or sarcastic. They only work in
          English. The <Link href="/docs/reference">reference</Link> lists them all.
        </li>
        <li>
          <code>normalize</code>: says “₹1,499” and “25/12” as words. Set it to false to leave them
          as they are.
        </li>
        <li>
          <code>use_words</code>: uses your own{" "}
          <Link href="/docs/pronunciation">pronunciations</Link>.
        </li>
        <li>
          <code>format</code>: <code>mp3</code> or <code>wav</code>.
        </li>
      </ul>

      <h2 id="moments">Pause, laugh and spell</h2>
      <p>Put these inside your text, where they should happen.</p>
      <div className="wide">
        <table>
          <thead>
            <tr>
              <th scope="col">Write</th>
              <th scope="col">You hear</th>
            </tr>
          </thead>
          <tbody>
            {[
              ['<break time="1s"/>', "One second of silence. 500ms works too, up to 30s"],
              ["[laughter]", "A laugh"],
              ["<spell>AB12</spell>", "Letters and numbers one by one"],
              ['<speed ratio="0.8"/>', "Slower from here on. 0.6 to 1.5"],
              ['<volume ratio="1.5"/>', "Louder from here on. 0.5 to 2"],
              ['<emotion value="sad"/>', "A new feeling from here on, in English"],
            ].map(([write, hear]) => (
              <tr key={write}>
                <td>
                  <code>{write}</code>
                </td>
                <td>{hear}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <p>
        Something in angle brackets costs one credit, however long it is. <code>[laughter]</code>{" "}
        costs its ten characters.
      </p>

      <h2>Play it while it is made</h2>
      <p>
        <code>/v1/speech</code> sends the first sound before the last word is ready. Pass the pieces
        on as they come, and people hear your app answer sooner. If the connection breaks before the
        end, the speech failed. A whole answer is always whole.
      </p>

      <h2>Long scripts</h2>
      <p>
        A job is made in the background. Ask for it every few seconds until <code>status</code> is{" "}
        <code>succeeded</code>, then download the audio. A{" "}
        <Link href="/docs/webhooks">webhook</Link> saves you the asking.
      </p>
      <Code
        label="Make a long script"
        samples={{
          curl: `# 1. Start. The answer has the job's id.
curl "${at}/v1/speech/jobs" \\
  -H "Authorization: Bearer $VOCABBIA_KEY" \\
  -H "Content-Type: application/json" \\
  -d '{"voice_id": "VOICE_ID", "text": "Once upon a time..."}'

# 2. See how far it is.
curl "${at}/v1/jobs/JOB_ID" -H "Authorization: Bearer $VOCABBIA_KEY"

# 3. Download it.
curl "${at}/v1/jobs/JOB_ID/audio" \\
  -H "Authorization: Bearer $VOCABBIA_KEY" --output story.mp3`,
          js: `import { writeFile } from "node:fs/promises";

const headers = {
  Authorization: \`Bearer \${process.env.VOCABBIA_KEY}\`,
  "Content-Type": "application/json",
};
const start = await fetch("${at}/v1/speech/jobs", {
  method: "POST",
  headers,
  body: JSON.stringify({ voice_id: "VOICE_ID", text: "Once upon a time..." }),
});
let job = await start.json();
if (!start.ok) throw new Error(job.error.message);

while (job.status === "queued" || job.status === "running") {
  await new Promise((next) => setTimeout(next, 3000));
  job = await (await fetch(\`${at}/v1/jobs/\${job.id}\`, { headers })).json();
}
if (job.status !== "succeeded") throw new Error(job.error);

const audio = await fetch(\`${at}/v1/jobs/\${job.id}/audio\`, { headers });
await writeFile("story.mp3", Buffer.from(await audio.arrayBuffer()));`,
          python: `import os, time, requests

api = "${at}/v1"
headers = {"Authorization": f"Bearer {os.environ['VOCABBIA_KEY']}"}

start = requests.post(
    f"{api}/speech/jobs",
    headers=headers,
    json={"voice_id": "VOICE_ID", "text": "Once upon a time..."},
)
job = start.json()
if not start.ok:
    raise SystemExit(job["error"]["message"])

while job["status"] in ("queued", "running"):
    time.sleep(3)
    job = requests.get(f"{api}/jobs/{job['id']}", headers=headers).json()
if job["status"] != "succeeded":
    raise SystemExit(job["error"])

audio = requests.get(f"{api}/jobs/{job['id']}/audio", headers=headers)
with open("story.mp3", "wb") as file:
    file.write(audio.content)`,
        }}
      />
      <p>Audio is kept for 90 days. Download what you want to keep for longer.</p>

      <h2 id="retries">Try again without paying twice</h2>
      <p>
        If a request times out, you can’t tell whether it worked. Send an{" "}
        <code>Idempotency-Key</code> header with something unique, such as your order number. When
        you send the same key and the same text again, you get the first result and pay once.
      </p>
      <Block name="Header">Idempotency-Key: order-1042</Block>
    </>
  );
}
