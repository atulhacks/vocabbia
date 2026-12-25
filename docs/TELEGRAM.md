# Telegram bot

The bot is a full Vocabbia client. The test for every screen: **could someone who has never used a bot finish this by tapping?**

## Rules

1. One idea per message, a line or two, then buttons.
2. Menus edit the same message. New messages are only for results.
3. Every screen leads to **Home**. Every task with steps shows "Step 1 of 4" and **Cancel**.
4. At most 6 voices or 8 languages on a page, then ◀ 2/9 ▶.
5. Commands exist, but nobody needs them: `/start`, `/voices`, `/style`, `/speed 1.15`, `/volume 1.3`, `/words`, `/clone`, `/history`, `/profile`, `/usage`, `/plan`, `/language`, `/help`, `/paysupport`, `/terms`.
6. Six buttons stay under the message box: Voices, Style, History, Home, Profile, Help.
7. The bot works in private chats only.
8. Bia says everything in English or Hindi. All her words are in `backend/internal/bot/words.go`, and a test checks that neither language misses any.

## Map

```text
/start ─┬─ no plan ──► Welcome ─┬─ ⭐ See plans ──► pay with Stars ────┐
        │                       ├─ 🔑 I have a code ──► type it ───────┤
        │                       └─ ▶ Hear examples (three samples)     │
        └─ has plan ──────────────────────► Home ◄─────────────────────┘
                                             │
   🎭 Voices  🎛 Style  ➕ Copy a voice  📖 My words  🕘 Made before  👤 Profile  ⭐ My plan  ❓ Help
```

## What people send

| They send | They get |
|---|---|
| Any words | A voice message. Over 500 letters, the bot says the price first |
| A voice message | "What shall I do with it?" Write it down, or copy the voice |
| A .txt file | The price, then the whole script read as one audio file |
| An access code | Their plan. The bot deletes the message with the code |

Under everything it says: again, other voice, speed, feeling, style and file. Choosing a speed or a feeling says the same words again, and keeps that choice for next time.

**Style** holds everything about the sound: 58 feelings (English only, because that is all Cartesia supports), speed, volume, language, model, voice message or MP3 file, and whether links and emoji are read. Language is worked out from the words unless someone picks one, and Hindi in English letters is recognised.

**Inside a text:** `(pause)`, `(pause 3)`, `(laugh)` and `(spell ABC)`. Links, usernames and emoji are left out, so nobody pays to hear them.

**My words** teaches names and brands: `Nguyen = win`, one on each line. The website and the API use the same list.

**Profile and usage:** member since, plan, credits, everything ever made, and what was used each day and where.

**Copying a voice:** a 10 to 60 second recording, its language, whose voice it is and their consent, then a name. The consent words are the same as on the website, and the record says it was given in Telegram.

**Voices:** a list for each language, their own, shared ones, favourites and a search, for everyone's, women's or men's voices. Each entry says who it sounds like, where it is from and how many accents it has. The card adds the description and every accent. Someone's own voice can also be shared, learn accents, be renamed and deleted.

**Sharing:** the owner says the speaker agreed and gets a link, `t.me/<bot>?start=v_<code>`. Whoever opens it can speak with the voice on their own credits, but not change it or hear what the owner made. Taking the link back takes the voice back from everyone.

## Access and payment

| Way in | What happens |
|---|---|
| Stars | A 30-day Stars subscription. We check the plan, the price, the person and the selling guard just before Telegram takes the Stars |
| Access code | Typed, or opened as `t.me/<bot>?start=<code>` |
| Website account | Someone who signs in to the website with Telegram has the same workspace here |

- Without a plan, only three samples, plans, help and the code box work. The API refuses everything else too.
- `STARS_ON_SALE` opens sales to everyone. Until then only testers can pay, and they get a button that returns their Stars.
- Prices are 430, 1,290 and 3,850 Stars. Telegram pays bots about $0.013 for a Star, so each brings in about what the same plan does on the website. Buyers pay Telegram more than that for their Stars.
- One workspace has one plan. Someone who pays on the website is not offered Stars until they cancel there, and the other way round.
- Changing plans moves unused credits along and stops the old plan at Telegram.
- Stars that bought nothing, such as one bill paid twice, are sent back at once.
- The bot never shows website prices or links to website checkout, because Telegram requires Stars for digital goods sold in a bot.

## How it's built

- Telegram calls our webhook. The bot sets that up itself when it starts, along with its commands and description. It needs only the token.
- Every call carries a secret made from the token. Each update is handled once, and its id is remembered for a day.
- Payments are saved **before** we tell Telegram "got it", so a payment is never lost: if we fail, Telegram sends it again, and each one counts once.
- Everything else is answered after "got it", because making speech takes longer than Telegram wants to wait. On a restart, the bot first finishes what it was making.
- The bot decides nothing. What it remembers about someone, such as their voice or the current step, is kept by the API, so any copy of the bot can answer.
- A step waits 30 minutes. After that, the bot says so, and never reads a late answer out loud.
- Buttons carry a short code such as `voice:<id>:a.hi.2`, within Telegram's 64 bytes. Old buttons open a fresh screen.
- Speech is sent as MP3, which Telegram plays as a voice message. Voice samples arrive as WAV, so `opusenc` converts them.
- Files are limited by Telegram: 20 MB in, 50 MB out. A longer script stays in the website's library.
- `internal/bot/bottest` is a pretend Telegram. The tests tap through whole journeys on the real API and a real database.

## Before sales open

- `SUPPORT_TELEGRAM`: the name `/paysupport` gives people.
- A way to return Stars to any customer, in the admin panel (phase 6). Until then only testers can take theirs back.
- The terms in `/terms`, checked by a lawyer.
