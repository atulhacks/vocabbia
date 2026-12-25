import Link from "next/link";
import { Block, Code } from "@/ui/docs/code";

export const metadata = { title: "Webhooks" };

export default function Page() {
  return (
    <>
      <h1>Webhooks</h1>
      <p className="intro">
        We call your server when a long script is ready, so it never has to ask.
      </p>

      <h2>Set one up</h2>
      <ol>
        <li>
          Make an address on your server that accepts <code>POST</code>. It must start with https://
          and be on the public internet.
        </li>
        <li>
          In the studio, open <Link href="/keys">Developers</Link> and press Add webhook. Save the
          signing secret as <code>VOCABBIA_WEBHOOK_SECRET</code>. You see it once.
        </li>
        <li>Open Messages and press Send a test. You see at once what your server answered.</li>
      </ol>

      <h2>What you receive</h2>
      <div className="wide">
        <table>
          <thead>
            <tr>
              <th scope="col">Type</th>
              <th scope="col">When</th>
            </tr>
          </thead>
          <tbody>
            <tr>
              <td>
                <code>job.succeeded</code>
              </td>
              <td>The audio of a long script can be downloaded</td>
            </tr>
            <tr>
              <td>
                <code>job.failed</code>
              </td>
              <td>It could not be made. It cost nothing</td>
            </tr>
            <tr>
              <td>
                <code>webhook.test</code>
              </td>
              <td>You pressed Send a test</td>
            </tr>
          </tbody>
        </table>
      </div>
      <p>
        Only jobs made with an API key count. What you make in the studio or in Telegram sends
        nothing.
      </p>
      <Block name="The message">{`{
  "type": "job.succeeded",
  "timestamp": "2026-12-25T10:00:00Z",
  "data": {
    "id": "job_0198c5b2-7f0e-7c11-9f4b-3a1f0a6b2c3d",
    "kind": "speech",
    "status": "succeeded",
    "credits_used": 1799
  }
}`}</Block>
      <p>
        It never has your text in it. With the ID, download the audio from{" "}
        <code>/v1/jobs/JOB_ID/audio</code>. A failed job has an <code>error</code> with a{" "}
        <Link href="/docs/errors">code</Link>.
      </p>

      <h2>Check that it came from us</h2>
      <p>
        Anyone can send something to your address, so check the signature before you trust it. We
        follow the{" "}
        <a href="https://www.standardwebhooks.com" rel="noreferrer">
          Standard Webhooks
        </a>{" "}
        rules, which have a ready-made library for most languages.
      </p>
      <Code
        label="Check a message"
        samples={{
          curl: `# There is nothing to run here: your server receives the message.
# These headers come with it:
#
#   webhook-id          the same for every try, so you can skip repeats
#   webhook-timestamp   seconds since 1970
#   webhook-signature   v1,<base64 of an HMAC-SHA256>
#
# What is signed: "<id>.<timestamp>.<body>"
# The key: the part of your secret after "whsec_", decoded from base64`,
          js: `// npm install express standardwebhooks
import express from "express";
import { Webhook } from "standardwebhooks";

const webhook = new Webhook(process.env.VOCABBIA_WEBHOOK_SECRET);
const app = express();

// The raw body matters: reading it as JSON first changes it, and the check fails.
app.post("/webhooks/vocabbia", express.raw({ type: "application/json" }), (request, response) => {
  let event;
  try {
    event = webhook.verify(request.body, request.headers);
  } catch {
    return response.sendStatus(400);
  }
  response.sendStatus(204); // Answer first, then do the work.
  if (event.type === "job.succeeded") console.log("Ready:", event.data.id);
});

app.listen(8080);`,
          python: `# pip install flask standardwebhooks
import os
from flask import Flask, request
from standardwebhooks.webhooks import Webhook, WebhookVerificationError

webhook = Webhook(os.environ["VOCABBIA_WEBHOOK_SECRET"])
app = Flask(__name__)

@app.post("/webhooks/vocabbia")
def vocabbia():
    try:
        event = webhook.verify(request.get_data(), dict(request.headers))
    except WebhookVerificationError:
        return "", 400
    if event["type"] == "job.succeeded":
        print("Ready:", event["data"]["id"])
    return "", 204

if __name__ == "__main__":
    app.run(port=8080)`,
        }}
      />

      <h2>When your server doesn’t answer</h2>
      <ul>
        <li>Answer with any 2xx status within 10 seconds. Do slow work afterwards.</li>
        <li>
          Otherwise we try again after 5 seconds, 5 minutes, 30 minutes, 2 hours, 5 hours, 6 hours
          and 10 hours.
        </li>
        <li>
          A message can arrive twice. Remember each <code>webhook-id</code>, and skip the ones you
          have seen.
        </li>
        <li>
          After five days without a single answer we stop calling. If your server answers{" "}
          <code>410</code>, we stop at once. You can start again under Messages.
        </li>
        <li>We don’t follow redirects, so give us the final address.</li>
      </ul>
    </>
  );
}
