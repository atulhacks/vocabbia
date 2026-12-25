import { apiAddress } from "@/lib/server";
import { Code } from "@/ui/docs/code";

export const metadata = { title: "Transcription" };

export default async function Page() {
  const at = await apiAddress();
  return (
    <>
      <h1>Transcription</h1>
      <p className="intro">Turn a recording into text.</p>
      <p>
        Send up to 15 minutes and 16 MB, as WAV, MP3, FLAC or OGG, and say which language is spoken.
        It costs one credit for each second. We don’t keep the recording.
      </p>
      <Code
        label="Transcribe a recording"
        samples={{
          curl: `curl --fail-with-body "${at}/v1/transcriptions" \\
  -H "Authorization: Bearer $VOCABBIA_KEY" \\
  -F "audio=@recording.wav" \\
  -F "language=en"`,
          js: `import { readFile } from "node:fs/promises";

const form = new FormData();
form.set("audio", new Blob([await readFile("recording.wav")]), "recording.wav");
form.set("language", "en");

const answer = await fetch("${at}/v1/transcriptions", {
  method: "POST",
  headers: { Authorization: \`Bearer \${process.env.VOCABBIA_KEY}\` },
  body: form,
});
const job = await answer.json();
if (!answer.ok) throw new Error(job.error.message);
console.log(job.text);`,
          python: `import os, requests

with open("recording.wav", "rb") as recording:
    answer = requests.post(
        "${at}/v1/transcriptions",
        headers={"Authorization": f"Bearer {os.environ['VOCABBIA_KEY']}"},
        files={"audio": recording},
        data={"language": "en"},
    )
job = answer.json()
if not answer.ok:
    raise SystemExit(job["error"]["message"])
print(job["text"])`,
        }}
      />
      <p>
        The answer comes when all of it is written down, so a long recording can take a while. Allow
        a few minutes before you give up.
      </p>
      <h2>Subtitles</h2>
      <p>
        When <code>has_captions</code> is true, <code>/v1/jobs/JOB_ID/captions?format=srt</code>{" "}
        gives you the same words with their times, ready for a video. <code>vtt</code> works too.
      </p>
      <h2>What we keep</h2>
      <p>
        The text is kept in your history, at <code>/v1/jobs/JOB_ID</code>. To remove it, use{" "}
        <code>DELETE</code> on the same address.
      </p>
    </>
  );
}
