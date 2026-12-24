# Telegram bot

The bot is a full Vocabbia client. The test for every screen: **could someone who has never used a bot finish this by tapping?**

## Rules

1. One idea per message, two short lines at most, then buttons.
2. Menus edit the same message. New messages are only for results.
3. Every screen has **Back** and **Home**. Every multi-step task shows "Step 1 of 3" and **Cancel**.
4. At most 6 choices on a page, then ◀ 2/9 ▶.
5. Commands exist, but nobody needs them: `/start`, `/speak`, `/voices`, `/clone`, `/plan`, `/help`, `/paysupport`.
6. The bot works in private chats only at launch.

## Map

```text
/start ─┬─ no plan ──► Welcome ─┬─ ⭐ Choose a plan ──► pay with Stars ─┐
        │                       ├─ 🔑 I have a code ──► redeem ─────────┤
        │                       ├─ 🔗 Connect website account ──────────┤
        │                       └─ ▶ Hear examples                      │
        └─ has plan ──────────────────────► Home ◄──────────────────────┘
                                             │
   🗣 Speak   🎭 Voices   ➕ Clone   📝 Transcribe   🕘 History   ⭐ Plan   ❓ Help
```

## Screens

**Welcome (no plan)**
```text
Hi! I'm Bia. I turn your words into voice.
Pick a plan to start.

[⭐ Choose a plan]
[🔑 I have a code]  [🔗 Connect account]
[▶ Hear examples]   [❓ Help]
```

**Home**
```text
Hi Ravi! Send me any text and I'll say it.
Voice: Asha   Credits: 38,420

[🎭 Voices]      [➕ Clone a voice]
[📝 Transcribe]  [🕘 History]
[⭐ My plan]     [❓ Help]
```

**Speak** needs no menu. Any text sent becomes speech, and the reply carries:
```text
🔊 voice message
Asha, 86 credits

[🔁 Again]  [🎭 Change voice]
[😊 Feeling] [⏩ Speed]  [⬇ File]
```
Feelings only work in English, because that is all Cartesia supports. For other voices, tapping Feeling says so and offers "Pick an English voice".

Text over 500 characters asks first: "This uses 1,240 of your 38,420 credits. Go ahead?"

**Voices**
```text
Choose a voice. Tap ▶ to listen.
[Yours] [Library] [Favourites]

[▶] [Asha, warm, Hindi ✅]
[▶] [Dev, deep, English]
 …up to 6
[◀]  2/9  [▶]
[🔎 Search] [🌐 Language] [🏠 Home]
```

**Clone**
```text
Step 1 of 3: Send a voice message.
Read this for 10 to 60 seconds, somewhere quiet:
"…short friendly paragraph…"
[✖ Cancel]

Step 2 of 3: Whose voice is this?
[🙋 Mine]  [🤝 Someone who agreed]  [✖ Cancel]
→ then a voice message saying the consent sentence

Step 3 of 3: Give it a name.
[Ravi's voice]  or type one   [✖ Cancel]

✅ "Ravi's voice" is ready!
[▶ Listen] [🗣 Use it] [🏠 Home]
```

**Transcribe:** send a voice message → "📝 Write it down" or "➕ Clone this voice" → the text, with [🔊 Read aloud] [🌐 Language] [🏠 Home].

**My plan:** plan, credits as a bar, renewal date, [⭐ Upgrade] [✖ Cancel renewal].

**Help:** six picture cards, one task each, with "Try it now" on every card.

## Access and payment

| Way in | What happens |
|---|---|
| Stars | A 30-day Stars subscription. We check the plan and selling guard before accepting, then unlock on the payment message |
| Access code | Typed once; only its hash is stored, and the bot deletes the message where Telegram allows |
| Website account | Someone who signed in to the website with Telegram is already linked: the bot opens with their voices and credits. Anyone else gets a link on the website, valid for 10 minutes |

- Telegram caps a subscription at 10,000 Stars per period. Our Stars prices are set in phase 4 from real payout rates.
- One workspace has one live plan. Someone who already pays on the website isn't offered Stars.
- Without a plan, only examples, plans and help work.

## When something goes wrong

| Situation | Message | Buttons |
|---|---|---|
| Clip too short | "That was 4 seconds. I need at least 10." | Try again, Cancel |
| Too noisy | "I can hear background noise. Try a quieter room?" | Try again, Use anyway |
| No credits | "You've used all your credits. They refill on 14 Jan." | See plans, Home |
| Busy | "Lots of people are talking! You're 3rd in line." | Cancel |
| Failed | "That didn't work. Your credits are back." | Try again, Home |

## How it's built

- Telegram calls our webhook. The bot answers in milliseconds and hands slow work to the queue, because Telegram resends updates that take too long.
- Each webhook call is checked with a secret token, and each update ID is handled once.
- Buttons carry a short typed code such as `v:list:own:2`, within Telegram's 64-byte limit. Buttons from an old message open a fresh screen instead of failing.
- The current step of a task is kept for 30 minutes. After that, the bot says so and offers to restart.
- All wording is in one file per language: English and Hindi at launch.
- Voice messages arrive as OGG, which Cartesia accepts for cloning.
- Phase 4 tests whether Cartesia's MP3 shows as a proper voice message. If not, the worker converts it to OGG Opus.
