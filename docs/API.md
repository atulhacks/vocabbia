# Vocabbia API

This page is for us. Developers read the guides at `/docs` on the website, whose reference is drawn from `/openapi.json`.

Base address: `https://api.<your-domain>/v1`. JSON in, JSON or audio out. The reference docs are generated from the same schemas that validate requests, so they can't drift apart.

## Ways in

| Who | How | Can reach |
|---|---|---|
| Developer | `Authorization: Bearer voc_live_…` | `/v1`, limited by the key's scopes |
| Website | `Authorization: Bearer <INTERNAL_KEY>` with the person's session in `X-Session` | `/v1`, for that person's workspace |
| Bot | `Authorization: Bearer <INTERNAL_KEY>` with `X-Workspace-Id` and `X-Source: telegram` | `/v1` and `/internal`, for that workspace |
| Team | The website, for someone signed in whose role is `admin` or `support`. Everyone else gets a 404 | `/internal/staff` |
| Admin key | `Authorization: Bearer <ADMIN_KEY>`, for the first admin and for scripts | `/admin` |

**Key rules**
- Keys are 256-bit random values, stored as SHA-256 hashes and shown once.
- Scopes: `speech:write`, `voices:read`, `voices:write`, `usage:read`. A new key gets the first two unless you ask for others.
- A key can have an expiry date and a monthly credit cap.
- Revoking takes effect on the next request.
- When the plan ends, a key can still read, but can't make anything until the plan renews.
- The Starter plan has no API keys.

## Endpoints

**Working now**

| Method and path | Does | Credits |
|---|---|---|
| `POST /speech` | Speak up to 5,000 characters; the audio streams while it is made | 1 per character |
| `POST /speech/jobs` | Longer scripts, up to the plan's limit; returns a job | 1 per character |
| `GET /jobs`, `GET /jobs/{id}` | History and progress. The list takes `search`, `kind` and `source` | 0 |
| `POST /jobs/{id}/cancel` | Stop a waiting job and return its credits | 0 |
| `GET /jobs/{id}/audio` | Download or replay, for 90 days | 0 |
| `GET /voices`, `GET /voices/{id}` | Library and own voices, with search and filters | 0 |
| `POST /voices/clone` | Create a voice from a recording, with consent | 0 |
| `PATCH /voices/{id}`, `DELETE /voices/{id}` | Rename or recolour, delete | 0 |
| `GET /voices/{id}/sample` | Hear a voice. For your own, the latest thing you made with it | 0 |
| `PUT` or `DELETE /voices/{id}/favourite` | Mark a voice, or remove the mark | 0 |
| `POST /transcriptions` | Turn a recording of up to 15 minutes into text | 1 per second |
| `DELETE /jobs/{id}`, `POST /jobs/{id}/restore` | Remove work, and undo that for a day | 0 |
| `GET /usage`, `GET /me` | Daily use, plan and credits left | 0 |

`POST /speech/jobs` and `/jobs/{id}/audio` need file storage to be set up, as it is on the live service.

Also: `/words` (pronunciations), `/accents` and `/voices/{id}/accents/{accent}`, `/voices/{id}/share` and `/shared-voices/{code}`, `/jobs/{id}/captions`. The guides at `/docs` explain them.

**Not used from Cartesia, on purpose:** agents and phone calls (another product), the voice changer (switched off in August 2026), infill (joins two recordings; no screen needs it yet), watermark checks and Pro clones (later).

Batch transcription costs us 30 Cartesia credits a minute, so our 60 leave a margin. Whether cloning and localizing use Cartesia credits isn't stated in the docs; phase 1 measures it before these stay at 0.

### Internal and admin

- `/internal/sign-in`: the ways to sign in, and `/telegram` or `/google` to finish one. `/internal/session`: who is signed in, and signing out.
- `/internal/workspaces`: create a workspace. Under `/{id}`: `/redeem` an access code, and create, list and revoke `/keys`. 
- `/admin/access-codes`: create, list and revoke. This is how you give someone access without a payment. A code can last up to 366 days, and brings new credits every 30.
- `PUT /admin/workspaces/{id}/role`: let someone into the admin panel (`admin` or `support`), or take them off the team (`customer`). They must have signed in on the website once.
- `DELETE /admin/workspaces/{id}`: delete an account and everything in it.
- `POST /internal/messages`, `GET /internal/prices`: the website's contact forms and price list, which need no account.
- `/internal/staff/…`: what the admin panel uses. `overview`, `messages`, `provider`, `customers`, `payments`, `access-codes`, `activity`, `team`. Support may only read. Every change is written to the audit log in the same step, with who did it and why.
- `/internal/workspaces/{id}/billing`, `/checkout`: plans, payments and cancelling, for the website.
- `/internal/telegram`, `/internal/library`, `/internal/stars` and `/internal/workspaces/{id}/stars`: who is talking to the bot, public voices, and Telegram Stars.
- `/internal/workspaces/{id}/webhooks`: a customer's webhooks, their latest messages, and a test. Only the studio can change them, so a leaked key cannot send events elsewhere.
- `/webhooks/razorpay`: signature checked against the raw body, saved, answered, then processed.

## Example

```bash
curl https://api.example.com/v1/speech \
  -H "Authorization: Bearer $VOCABBIA_KEY" \
  -H "Idempotency-Key: order-1042" \
  -H "Content-Type: application/json" \
  -d '{"voice_id":"voice_…","text":"Namaste! Welcome to Vocabbia.","format":"mp3","speed":1.0}' \
  --output hello.mp3
```

Response headers include `X-Request-Id`, `X-Credits-Used` and `X-Credits-Remaining`.

## Errors

Every error has the same shape and says what to do next.

```json
{
  "error": {
    "code": "not_enough_credits",
    "message": "This needs 1,240 credits and you have 310. Shorten the text or upgrade your plan.",
    "request_id": "req_…",
    "details": { "needed": 1240, "available": 310 }
  }
}
```

| Status | Codes |
|---|---|
| 400 | `invalid_request`, `text_too_long`, `unsupported_audio` |
| 401 | `invalid_key`, `key_expired`, `signed_out` |
| 402 | `no_active_plan`, `not_enough_credits` |
| 403 | `missing_scope`, `plan_upgrade_required`, `consent_required`, `workspace_suspended` |
| 404 | `not_found` (also for things in another workspace) |
| 409 | `idempotency_conflict`, `voice_limit_reached`, `already_subscribed`, `too_late`, `sold_out` |
| 429 | `rate_limited`, `too_many_at_once` |
| 503 | `provider_unavailable`, `queue_full`, `not_available_yet` |

## Rules

- **When speech is charged.** Credits are held first. You pay when the speech is made, even if you hang up while it plays. If we fail, it costs nothing, and the connection breaks so half a file never looks whole.
- **Safe retries.** Send an `Idempotency-Key`. The same key and body returns the first result; a different body returns `409`.
- **Pages.** Lists return `next_cursor`. No page numbers, so nothing is skipped when new items arrive.
- **Limits.** Per minute and at the same time, set by the plan. `429` includes `Retry-After`.
- **IDs.** Prefixed: `voice_`, `job_`, `key_`, `ws_`. Cartesia's IDs are never shown.
- **Webhooks.** `job.succeeded` and `job.failed`, for long scripts made with a key. Signed the Standard Webhooks way, tried eight times in about a day, and stopped after five days without an answer.
- **Versions.** Breaking changes go to `/v2`. Additions don't break `/v1`.

## Cartesia gateway

`backend/internal/cartesia` is the one place that knows Cartesia exists.

| Job | Detail |
|---|---|
| Model | `sonic-3.6`, API version `2026-08-14`, both pinned in config |
| Slots | Takes one of the shared speech slots before every call |
| Cost | Counts characters before the call and checks daily against Cartesia's usage API, using a separate admin key |
| Failures | Timeouts, one safe retry, circuit breaker, Cartesia errors turned into ours |
| Voices | Every cloned voice is created `private` and recorded to its workspace. If saving fails, the Cartesia voice is deleted |
| Library | Cartesia's public voices are copied into our database nightly, so browsing is instant |
| Clone clips | 10 to 60 seconds. We accept WAV, MP3, FLAC and OGG, checked by content. The website turns browser recordings into WAV |
| Transcription | `ink-whisper` for uploaded files; the newer `ink-2` isn't available for files yet |
