# Vocabbia: project plan

Vocabbia is a paid voice studio. People clone a voice, type words, and hear them spoken. They can use it from a website, a Telegram bot, or our own API. Cartesia makes the audio; Vocabbia adds accounts, access, billing, limits and a friendly experience.

| Document                             | What it settles                                   |
| ------------------------------------ | ------------------------------------------------- |
| [Architecture](docs/ARCHITECTURE.md) | Apps, stack, how a request flows, hosting         |
| [Database](backend/internal/db/migrations/00001_initial.sql) | Every table, index and credit function (tested)   |
| [API](docs/API.md)                   | Keys, endpoints, errors, limits, Cartesia gateway |
| [Design](docs/DESIGN.md)             | Colour, type, spacing, screens, mascot            |
| [Telegram bot](docs/TELEGRAM.md)     | Every screen, button and flow                     |

## Decisions made

| Topic        | Decision                                                                    |
| ------------ | --------------------------------------------------------------------------- |
| Web payments | Razorpay Subscriptions, in INR                                              |
| Bot payments | Telegram Stars. Telegram requires Stars for digital goods sold inside a bot |
| Mascot       | **Bia**, a soft 3D sound creature whose body ripples with the voice         |
| Look         | Warm and playful, light first, dark mode included                           |
| Free use     | None. Every speech, clone or transcription needs an active plan             |
| Hosting      | Render first, in Docker, so it can move to a VPS, Railway, AWS or Azure     |
| Language | Go for the backend (API, bot, worker), TypeScript for the website |

**How I read "access from our API":** our API is the only door. The website and bot never talk to Cartesia or the database directly for product work. Access is unlocked by a Razorpay payment, a Stars payment, or an **access code** you generate through the admin API. Paying customers can also create their own API keys.

## What was wrong last time, and the fix

I read the `ellestudio` code. Parts are solid (ownership records, a fair queue, atomic limits), but the shape could not become this product.

| ellestudio                                                                       | Vocabbia                                           |
| -------------------------------------------------------------------------------- | -------------------------------------------------- |
| The bot _was_ the product; the web app was only an admin panel                   | One API, with the web app and bot as equal clients |
| No plans, payments or customer API keys                                          | Billing, credits and keys come first               |
| Daily free allowance and referral characters                                     | Credits from a paid plan, recorded in a ledger     |
| Settings spread over many environment variables and three limit systems          | Limits belong to the plan, in one table            |
| Groups, guest mode, broadcasts and referrals arrived before the core was settled | Core flow first; extras wait for phase 6           |

## Features

**Launch**

- Text to speech with speed, volume and emotion (English only), live playback, and MP3 or WAV download
- Instant cloning from a 10 to 60 second recording, with consent recorded
- Voice library with search, language filter, previews and favourites
- Accent localization for your own voices
- Transcription, with "read this aloud" on the result
- Long scripts: split by sentence, generated in parts, joined into one file
- Captions (SRT) from word timings
- Pronunciation dictionary for names and brands
- History with replay, download and "use these settings again"
- API keys, usage charts and customer webhooks
- Admin: customers, access codes, plans, Cartesia usage, abuse reports, audit log

**Later:** several speakers in one script, teams, bot groups and inline mode, Pro voice clones (the Startup plan includes only 2 slots).

**Not possible:** changing one recording into another voice. Cartesia switched off its Voice Changer on 20 August 2026.

## Plans and capacity

One credit is one character of speech, as at Cartesia. The Startup plan is $49 a month for 1.25M credits, 5 speech requests at a time, and overage off unless you turn it on ($45 per extra 1M).

These prices are **proposals**. Cost assumes ₹90 per dollar, and excludes GST and payment fees.

|                             | Starter | Creator    | Studio  |
| --------------------------- | ------- | ---------- | ------- |
| Price per month             | ₹499    | ₹1,499     | ₹4,499  |
| Credits                     | 40,000  | 150,000    | 500,000 |
| Roughly, in speech          | 53 min  | 3 h 20 min | 11 h    |
| Own voices                  | 3       | 10         | 30      |
| Requests at once            | 1       | 2          | 3       |
| Bot and web                 | Yes     | Yes        | Yes     |
| API keys                    | No      | Yes        | Yes     |
| Cartesia cost if fully used | ₹141    | ₹529       | ₹1,764  |

- **Break-even:** Cartesia plus hosting is about $332 (₹29,880) a month, which is 60 Starter or 20 Creator customers. Render's workspace plan is extra.
- **Ceiling:** 1.25M credits covers 31 Starter, 8 Creator or 2 Studio customers using everything they paid for.
- **Selling guard:** new sign-ups pause when credits sold reach a limit you set, first 1.1M. You then upgrade or turn on overage. Without this, paying customers could find the service empty.

## Risks to settle before launch

1. **Cartesia permission.** Their terms allow commercial use on paid plans, but bar using the service to develop competing products, and don't mention reselling. A cloning studio with its own API is close to that line. **Email Cartesia and get a written yes before building phase 5.**
2. **Privacy.** Cartesia's terms let it train on inputs unless you opt out. Opt out before the first customer.
3. **Consent.** Cartesia requires explicit permission from the person whose voice is cloned. We store who agreed, when, and to which wording, plus a spoken consent clip.
4. **AI labelling in India.** The IT Rules amended in February 2026 cover AI-made audio and expect labels and quick takedowns. We label downloads, keep Cartesia's watermark, and give a report form. Have a lawyer check how the rules apply.
5. **Telegram and web payments.** Selling in the bot uses Stars only. Opening an account bought on the website is not clearly addressed in Telegram's rules, so the bot never shows web prices or links to web checkout.
6. **Razorpay approval.** Voice cloning may get extra review, so apply early. UPI Autopay, foreign cards and recurring limits still need checking on your account.
7. **Adults only.** Cartesia bans content about people under 18. The bot should be simple enough for a kid, but accounts are for adults.

## Roadmap

Each phase ends with something you can use, and the next one starts only when its check passes.

| Phase            | Builds                                                                       | Done when                                                                          |
| ---------------- | ---------------------------------------------------------------------------- | ---------------------------------------------------------------------------------- |
| 0. Foundation    | Monorepo, database, CI, Docker, design tokens, empty apps on Render          | All four apps deploy from one push and report healthy                              |
| 1. API core      | Cartesia gateway, keys, credits, speech, voices, cloning, admin access codes | A code unlocks a workspace, a key makes speech, and credits match to the character |
| 2. Web studio    | Sign-in, Speak, Voices, Clone, Library, Transcribe, Bia                      | A new person redeems a code and hears their cloned voice on a phone, unaided       |
| 3. Payments      | Razorpay, plan page, invoices, selling guard                                 | A test payment unlocks; failure, cancel and repeat webhooks behave correctly       |
| 4. Telegram      | Bot, Stars, account linking                                                  | The full path from /start to a cloned voice works using buttons only               |
| 5. Developer API | Docs site, key page, webhooks, usage charts                                  | An outside developer makes speech using only the docs                              |
| 6. Launch        | Admin panel, monitoring, load test, legal pages, then the "later" list       | 50 people at once queue fairly and nobody is double-charged                        |

**Status, 26 December 2026:** phase 0 is live. Phase 1 is live and speaks through the real Cartesia: a code unlocks a workspace, a key makes speech, long scripts and replays are kept in Cloudflare R2, and our credits match the characters. A real voice was cloned from a 21-second recording, with consent recorded, and speaks Hindi and English. To finish it: compare Cartesia's own charge with ours. Phase 2 is built: sign-in, Speak, Voices, Clone, Library, Transcribe, Plan and Bia. To finish it: switch on Telegram sign-in, then have a new person clone their voice on their own phone. Subtitles for transcripts, pronunciations, accents, voice sharing, three models, 58 feelings and pauses were added on 25 December, on the website, in the bot and in the API. Phase 3 is live in Razorpay's test mode: a test card payment opened Starter, its signed notices arrived, and checking again did not add credits twice. Renewals, failed payments and refunds have only been tested against a pretend Razorpay. To finish it: cancel a paid plan and refund a payment on the real one. Phase 4 is built and tested against a pretend Telegram: speaking, voices, cloning, transcription, long scripts, history, Stars and access codes, in English and Hindi. It passed its check on the real Telegram: from /start to a cloned voice in a minute and a half, and the voice speaks. Nobody has paid with real Stars yet. Phase 5 is built: guides and a reference at `/docs`, signed webhooks, credits for each key, and usage by where it was made. Every example in the guides was copied from the pages and run, in cURL, JavaScript and Python. To finish it: have a developer who has never seen Vocabbia make speech using only the guides. Phase 6 has begun: the admin panel is built (overview, customers, payments with refunds, access codes, Cartesia's count, activity and team). Built since: alerts to the team's Telegram, the public pages Razorpay asks for (about, pricing, contact, terms, privacy, refunds), a form to report misused voices with an inbox in the panel, deleting an account, and a test with 50 people at once. The law texts are drafts until a lawyer has read them.

## What I need from you

| When    | What                                                                               |
| ------- | ---------------------------------------------------------------------------------- |
| Now     | Email Cartesia about reselling; start Razorpay verification                        |
| Phase 0 | Render account, a domain name, a storage bucket (S3-compatible)                    |
| Phase 1 | Cartesia API key plus an admin key, entered by you in Render, never in chat or git |
| Phase 4 | The bot's token from @BotFather, entered by you in Render, never in chat or git    |
