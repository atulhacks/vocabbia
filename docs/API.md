# Vocabbia API

Base address: `https://api.<your-domain>/v1`. JSON in, JSON or audio out. The reference docs are generated from the same schemas that validate requests, so they can't drift apart.

## Ways in

| Who | How | Can reach |
|---|---|---|
| Developer | `Authorization: Bearer voc_live_…` | `/v1`, limited by the key's scopes |
| Website | Sign-in cookie | `/v1` and `/internal` |
| Bot | Service secret plus the Telegram user ID | `/v1` and `/internal`, as that person |
| Admin | Sign-in cookie, admin role, passkey | `/admin` |

**Key rules**
- Keys are 256-bit random values, stored as SHA-256 hashes and shown once.
- Scopes: `speech:write`, `transcriptions:write`, `voices:read`, `voices:write`, `usage:read`.
- A key can have an expiry date and a monthly credit cap.
- Revoking takes effect on the next request.
- Keys stop working when the plan ends and work again when it renews.

## Endpoints

| Method and path | Does | Credits |
|---|---|---|
| `POST /speech` | Speak up to the plan's text limit; streams audio | 1 per character |
| `POST /speech/jobs` | Long script; returns a job | 1 per character |
| `GET /jobs`, `GET /jobs/{id}` | History and progress | 0 |
| `POST /jobs/{id}/cancel` | Stop a waiting job and return its credits | 0 |
| `GET /jobs/{id}/audio`, `/captions` | Short-lived download link | 0 |
| `POST /transcriptions` | Speech to text; returns a job | 60 per minute |
| `GET /voices` | Library and own voices, with search and filters | 0 |
| `POST /voices/clone` | Create a voice from a recording, with consent | 0 |
| `POST /voices/{id}/localize` | Same voice, another accent | 0 |
| `PATCH /voices/{id}`, `DELETE /voices/{id}` | Rename, delete | 0 |
| `GET`, `POST`, `PATCH`, `DELETE /pronunciations` | Dictionaries | 0 |
| `GET /usage`, `GET /me` | Credits left, plan, daily use | 0 |
| `POST`, `GET`, `DELETE /webhooks` | Tell your server when a job finishes | 0 |

Batch transcription costs us 30 Cartesia credits a minute, so 60 leaves a margin. Whether cloning and localizing use Cartesia credits isn't stated in the docs; phase 1 measures it before these stay at 0.

### Internal and admin

- `/internal`: plan checkout, redeem an access code, create and revoke keys, create a Telegram link code.
- `/admin/access-codes`: create, list and revoke. This is how you give someone access without a payment.
- `/admin/customers`, `/admin/plans`, `/admin/provider`, `/admin/reports`, `/admin/audit`.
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
| 401 | `invalid_key`, `key_expired` |
| 402 | `no_active_plan`, `not_enough_credits` |
| 403 | `missing_scope`, `consent_required`, `workspace_suspended` |
| 404 | `not_found` (also for things in another workspace) |
| 409 | `idempotency_conflict`, `voice_limit_reached` |
| 429 | `rate_limited`, `too_many_at_once` |
| 503 | `provider_unavailable`, `queue_full` |

## Rules

- **Safe retries.** Send an `Idempotency-Key`. The same key and body returns the first result; a different body returns `409`.
- **Pages.** Lists return `next_cursor`. No page numbers, so nothing is skipped when new items arrive.
- **Limits.** Per minute and at the same time, set by the plan. `429` includes `Retry-After`.
- **IDs.** Prefixed: `voice_`, `job_`, `key_`. Cartesia's IDs are never shown.
- **Webhooks.** Signed with HMAC-SHA256 and a timestamp, retried for 24 hours.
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
| Clone clips | 10 to 60 seconds. Accepted: flac, mp3, mpeg, mpga, oga, ogg, wav, webm |
| Transcription | `ink-whisper` for uploaded files; the newer `ink-2` isn't available for files yet |
