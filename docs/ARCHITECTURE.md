# Architecture

## The shape

```text
 Browser ──► web (Next.js) ─┐
 Telegram ─► bot (Go) ──────┼──► api (Go) ────► Postgres   accounts, credits, jobs, queue
 Developer ─────────────────┘        │              │
 Razorpay ─── payment webhooks ─────►│              │
                                     │              ▼
                                     │           worker ──► file storage (S3 API)
                                     │              │
                                     └── Cartesia gateway ──► Cartesia
```

- **api** holds every business rule. If it isn't in the API, it doesn't exist.
- **web** and **bot** only show screens and call the API.
- **worker** does anything slow: long scripts, checking payments, deleting voices, cleanup.
- **Only `backend/internal/cartesia` may call Cartesia.** Swapping or adding a provider touches one folder.

## Stack

Versions checked on 24 December 2026.

| Part | Choice | Why |
|---|---|---|
| Backend | Go 1.27 | Fast, small, easy to run, and good at many slow connections at once |
| API | Go's own router with Huma 2 | One Go type validates a request and writes the API docs |
| Database | Postgres 18, pgx, sqlc, goose | We write SQL, and sqlc turns it into checked Go code |
| Queue | River, inside Postgres | A job and its credits are saved in one step, so neither exists without the other |
| Sign-in | Our own, in the API: Telegram first, Google ready to switch on, email link once there is a domain to send from | Sessions stay in our database, and signing in with Telegram links the website to the bot |
| Bot | go-telegram/bot | Current with Telegram's API, no other dependencies |
| Payments | Razorpay over plain HTTP, Telegram Stars | Their Go SDK returns untyped maps and cannot be cancelled, and we need eight calls |
| Website | TypeScript, Next.js 16.5, React 19.3, Tailwind 4.3 | Standalone output runs in any container |
| Components | Our own, on native dialogs and popovers, with TanStack Query for data | The browser supplies the accessible behaviour, so there is little to ship or update |
| 3D | three.js | One hand-built character needs no scene library |
| Tests | Go's own test tool, Playwright | Real Postgres in tests, and real browser flows |

The website's API types are written by hand in `web/lib/api.ts`, and cover only what the studio uses.

**No Redis.** River, speech slots, rate limits and bot steps all fit in Postgres at our size. That is one less service to pay for and to break.

## Folders

```text
backend/                 one Go program: vocabbia api | worker | bot | migrate
  cmd/vocabbia/          starts the chosen service
  cmd/dev/               runs everything on a developer's computer
  internal/
    api/                 /v1 (customers), /internal (web, bot and admin panel), /admin, /webhooks
    bot/                 screens and buttons only
    worker/              queue jobs and scheduled jobs
    db/                  migrations, SQL queries and the Go code made from them
    config/, web/        settings, logging, running a web server
    core/                every rule: access, credits, speech, voices
    cartesia/            the only code that calls Cartesia
    audio/, storage/     checking recordings, keeping files
    language/            which language a text is in
    razorpay/            payments on the website
    telegram/            returning Stars from the admin panel
web/                     Next.js: marketing, studio, developer docs, admin
  app/                   pages, sign-in, and the proxy to the API
  lib/                   server calls, data, sound, recording, looks
  ui/                    design tokens, components, screens, Bia
```

The linter enforces the direction (`backend/.golangci.yml`). For example, the bot can't touch the database.

## How speech is made

1. The API checks the key or session, then the plan, scope and rate limit.
2. It counts characters and **holds** that many credits. No active plan or too few credits stops here.
3. **Short text** streams back as it is generated. **Long text** becomes a job: the API saves the job and queues it in one transaction, answers `202`, and the worker takes over.
4. The gateway takes a speech slot, calls Cartesia, then releases the slot.
5. The audio is stored. Credits are **settled** on success or **given back** on failure.
6. The web page updates live, the bot sends the audio, and the customer's webhook fires.

A minute-by-minute check releases holds left behind by a crash.

## Five slots for everyone

The Startup plan allows 5 speech requests at once. This is the tightest limit in the system.

- Slots are rows in Postgres, so the API and the worker count together. A limit inside the queue would miss live streams.
- Long scripts use at most two of the five, so someone waiting at a screen always gets a turn. They give their slot back after every part.
- Each slot has a time limit, so a crashed process can't keep one.
- Each customer gets only their plan's share.
- A live request waits up to 10 seconds for its turn, then the API answers `503` with `Retry-After`.
- Paid Cartesia plans also queue up to 10 times the limit. We treat that as a safety net only.
- The slot count is a setting (`SPEECH_SLOTS`), so moving to Scale (15 slots) needs no code change.

## When things go wrong

| Problem | What happens |
|---|---|
| Cartesia times out or returns 5xx | One retry if no audio was sent yet, otherwise credits return |
| Cartesia keeps failing | A circuit breaker pauses new work for 30 seconds and shows a clear message |
| Our Cartesia credits run low | Alerts at 70%, 85% and 95%; new sales pause |
| Postgres is down | Everything stops with a clear error, and work continues where it left off |
| A payment webhook repeats | Its ID is already stored, and each paid month counts once, so nothing happens twice |
| A payment webhook never arrives, or arrives late | The worker asks Razorpay itself: every minute during a purchase, hourly while a payment is failing, and daily otherwise |
| A monthly payment fails | The plan stays open while Razorpay tries for three more days, then closes here and at Razorpay |
| Someone changes plans | The new one starts when it is paid, unused credits move along, and the old one is cancelled at Razorpay |
| A payment is refunded in full, or a bank takes it back | The plan it paid for closes |
| A customer's server doesn't take a webhook | Seven more tries over about a day, in a queue of its own, so it never holds up speech |
| Telegram repeats an update | Its ID is remembered for a day |

## Payments

A webhook is only a reason to look. `core/billing.go` then asks Razorpay for the subscription and its invoices, and makes our records match. That check can run twice, late or out of order without harm, so the webhook, the page someone waits on after paying, and the regular check all use the same one.

- Card numbers go straight from the browser to Razorpay. We keep ids, amounts and receipt links.
- With `rzp_test_` keys, only workspaces marked as testers can buy (`PUT /admin/workspaces/{id}/tester`), because test cards are public and speech costs real money.
- `CREDITS_FOR_SALE` is the selling guard: a plan shows as full once every customer together could use more than that in a month.

Telegram Stars work the other way round: Telegram only tells the bot, once. So the bot answers Telegram after the payment is saved, and `core/stars.go` keeps a list of what the bot still has to do at Telegram, such as stopping a replaced plan or returning Stars. [TELEGRAM.md](TELEGRAM.md) has the rest.

## Security and privacy

- **The browser only talks to the website.** `web/app/api/v1` adds the session and passes requests on, streaming both ways. The API works out the workspace from the session, so the website can't ask for someone else's.
- Sessions are random tokens in a cookie that scripts can't read, stored as hashes, and last 60 days. Anything that changes data must come from our own pages.
- API keys and access codes are stored only as hashes and shown once.
- Everything in `/v1` needs an active plan unless an operation is marked `open`. Only `/v1/me` is. A test walks every operation as someone without a plan.
- Every studio page asks `member()` first. Someone without a plan sees only `/unlock`, and nothing of the studio.
- The Cartesia key lives only in `api` and `worker`. We never give browsers Cartesia tokens, because that use would skip our credits.
- Every query for customer data goes through a function that requires a workspace ID, and tests try to read across workspaces.
- Recordings sent for transcription are never stored. Work removed from the library is wiped a day later.
- Voice samples are deleted 30 days after cloning. Generated audio is kept 90 days. Consent records stay while the voice exists, then as long as legal advice requires.
- Uploads are checked by content, not file name, and limited to 16 MB, which is Cartesia's limit.
- Logs never contain script text, keys or audio links.
- Customer webhook addresses can only lead to the public internet, on port 443. This is checked on the address we actually connect to, after the name is looked up, so changing where a name points gets nobody inside. Redirects are not followed.
- Webhook signing secrets are locked with `SECRETS_KEY`, which is not in the database.

## Hosting on Render

| Service | Size | Copies | Per month |
|---|---|---|---|
| api | 1 CPU, 2 GB | 2 to 4 | $50 to $100 |
| worker | 1 CPU, 2 GB | 2 to 3 | $50 to $75 |
| web | 1 CPU, 2 GB | 2 to 4 | $50 to $100 |
| bot | 0.5 CPU, 512 MB | 2 | $14 |
| Postgres | 1 CPU, 4 GB, 15 GB disk | 1 plus a standby | $119 |
| **Total** | | | **$283 to $408** |

The workspace plan, file storage and email are extra. Copies are added and removed by load.

- **Two copies of everything**, so one failing or restarting is never noticed. If the database fails, Render switches to the standby after about 30 seconds.
- **Bigger machines wouldn't help yet.** Cartesia's Startup plan runs 5 requests at once, and that limit is reached long before these machines are busy.
- **Safe deploys.** The API's pre-deploy step runs migrations. Workers wait until the database matches their version.
- **100 database connections** are shared by every copy, counted twice because old and new run together during a deploy. `internal/db/db.go` has the sum.
- **Previews.** Put `[render preview]` in a pull request's title to get a small, separate copy of everything for 3 days.
- Free Render services aren't suitable: web services sleep after 15 minutes, and free Postgres expires after 30 days.
- One `render.yaml` describes everything.
- Paid Postgres can be restored to an earlier moment. We add a nightly export to our own storage.
- **Moving hosts:** the backend and the website are two Docker images that need only `DATABASE_URL`, S3 settings and secrets. A `compose.yaml` runs the same images on a VPS or locally. Nothing uses a Render-only feature.

## Choices to revisit

| Choice | Revisit when |
|---|---|
| One Cartesia account for everyone | Speech waits pass 10 seconds at busy times |
| Bot as a separate $7 service | Cost matters more than separation; it can run inside `api` |
| No Redis | Limits and slots become a measurable share of database work in the phase 6 load test |
| `jobs` as one table | It passes about 50 million rows, then partition by month |

## The admin panel

At `/admin` on the website, for people on the team. It is the only place that looks across customers.

- **Who gets in** is `users.role`. It is read on every request, so taking someone off the team works at once. To anyone else the address does not exist. The first admin is made with the admin key: `PUT /admin/workspaces/{id}/role`.
- **Support looks, admins change.** The API decides this, and the buttons only follow it.
- **Every change leaves a note** in `audit_log`: who, what, to whom and why. The last admin cannot be removed.
- **Private words stay private.** The panel shows what kind of work someone did and what it cost, never what they wrote, said or recorded.
- **Refunds** go through Razorpay with an idempotency key, or through Telegram for Stars. Our records then follow what Razorpay says, as they do for refunds made in its own dashboard. A full refund closes the plan it paid for.
- **Cartesia's own count** needs `CARTESIA_ADMIN_KEY`. Without it that page explains how to add one.

## Alerts and messages

- **The API looks for trouble every minute** (`internal/core/alerts.go`): a stopped worker, failing requests, late scripts, unhandled payment notices, file storage that refuses our key, few Cartesia credits, and plans that are nearly sold out. The storage is tried by saving a tiny file, `check.txt`, every five minutes. It is the API and not the worker, so a stopped worker is noticed too.
- Every admin who has used the bot hears about it in Telegram once it has lasted two minutes, again after 12 hours, and when it is over. The `alerts` table and a lock keep several copies of the API from saying it twice.
- **Messages from the contact and report pages** go to `messages`, reach the admins the same way, and are settled in the panel's Inbox. One address can send five an hour.
- **Deleting an account** (`Core.Erase`) stops the plan, deletes the voices at Cartesia, wipes scripts, recordings, names and sign-ins, and keeps payments without a name.
- Who runs Vocabbia comes from `BUSINESS_NAME`, `BUSINESS_ADDRESS`, `SUPPORT_EMAIL`, `SUPPORT_PHONE`, `SUPPORT_TELEGRAM` and `GRIEVANCE_OFFICER` on the website, because this repository is public.

## Fifty people at once

`internal/api/crowd_test.go` sends 150 clips from 50 people at the same moment through a provider that takes five at a time. Nobody may be charged twice, nobody may be left out, and the slowest may not wait more than three times as long as the middle one.
