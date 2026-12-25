import { Block } from "@/ui/docs/code";

export const metadata = { title: "Errors and limits" };

const ERRORS: [number, string, string][] = [
  [400, "invalid_request", "Something in the request needs fixing. The details say what."],
  [400, "text_too_long", "Shorten the text, or send it as a job."],
  [400, "unsupported_audio", "The recording can’t be read, or is too short or too long."],
  [401, "invalid_key", "Check the key. It may have been revoked."],
  [401, "key_expired", "Create a new key."],
  [402, "no_active_plan", "The plan has ended. Renew it to go on."],
  [402, "not_enough_credits", "The details say how many you need and have."],
  [403, "missing_scope", "This key has no permission for that. Create one that does."],
  [403, "plan_upgrade_required", "Your plan doesn’t include this."],
  [403, "consent_required", "The speaker has to agree before a voice is copied."],
  [404, "not_found", "It doesn’t exist, or belongs to someone else."],
  [409, "idempotency_conflict", "This Idempotency-Key was used for a different request."],
  [409, "voice_limit_reached", "Delete a voice to make room."],
  [409, "too_late", "It has already started, finished or been used."],
  [429, "rate_limited", "Too many requests in a minute. Wait as long as Retry-After says."],
  [429, "too_many_at_once", "Wait for one of your clips to finish."],
  [500, "internal_error", "Our mistake. Try again, and send us the request_id if it stays."],
  [503, "queue_full", "Everyone is talking at once. Wait as long as Retry-After says."],
  [503, "provider_unavailable", "Speech is resting for a moment. Wait, and try again."],
];

export default function Page() {
  return (
    <>
      <h1>Errors and limits</h1>
      <p className="intro">Every error looks the same, and says what to do next.</p>
      <Block name="An error">{`{
  "error": {
    "code": "not_enough_credits",
    "message": "This needs 1240 credits and you have 310. Shorten the text or upgrade your plan.",
    "request_id": "req_7d0c1a52-6f1e-4b8e-9a51-0c1f2f7b1f7e",
    "details": { "needed": 1240, "available": 310 }
  }
}`}</Block>
      <p>
        Let your code look at <code>code</code>, which never changes. <code>message</code> is for
        people, and may.
      </p>

      <h2>Codes</h2>
      <div className="wide">
        <table>
          <thead>
            <tr>
              <th scope="col">Status</th>
              <th scope="col">Code</th>
              <th scope="col">What to do</th>
            </tr>
          </thead>
          <tbody>
            {ERRORS.map(([status, code, advice]) => (
              <tr key={code}>
                <td>{status}</td>
                <td>
                  <code>{code}</code>
                </td>
                <td>{advice}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <p>
        Trying again helps with 429, 500 and 503. When there is a <code>Retry-After</code> header,
        wait that many seconds first. The others need a change.
      </p>

      <h2>Limits</h2>
      <div className="wide">
        <table>
          <thead>
            <tr>
              <th scope="col">Plan</th>
              <th scope="col" className="num">
                Requests a minute
              </th>
              <th scope="col" className="num">
                Clips at once
              </th>
              <th scope="col" className="num">
                Characters in a job
              </th>
            </tr>
          </thead>
          <tbody>
            <tr>
              <td>Creator</td>
              <td className="num">60</td>
              <td className="num">2</td>
              <td className="num">20,000</td>
            </tr>
            <tr>
              <td>Studio</td>
              <td className="num">120</td>
              <td className="num">3</td>
              <td className="num">50,000</td>
            </tr>
          </tbody>
        </table>
      </div>

      <h2>Credits</h2>
      <ul>
        <li>One credit is one character of speech, or one second of transcription.</li>
        <li>Letters count the way people see them, in every alphabet.</li>
        <li>Something that fails costs nothing.</li>
        <li>
          Speech that was made is paid for, even if your app hangs up before the end. Use an
          Idempotency-Key to fetch it again for free.
        </li>
      </ul>
    </>
  );
}
