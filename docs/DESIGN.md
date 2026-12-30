# Design

**Idea: sound you can touch.** Voices look like stacking toys, in flat fields of candy colour with fat, friendly type. Bia is the one loud thing on screen, and everything around her stays large and obvious.

The working version is in [preview/index.html](preview/index.html). Where this page and the preview disagree, the preview wins.

## Principles

1. **One tangerine button per screen.** It says what happens: "Speak it", "Save my voice".
2. **Hear before you read.** Every voice, result and setting can be played.
3. **Three steps at most** for any task, with a visible way back.
4. **Say the cost first.** "Uses 84 of your 38,420 credits" sits beside the button.
5. **Plain words.** "Your voices", not "Voice assets".

## Bia, the mascot

Bia is a stack of **seven soft vinyl rings**, one for each band of sound, with low notes at the bottom. When she speaks, each ring swells with its band, so the mascot is also the sound meter. She has a floating bobble, two floating hands, two feet, glossy eyes and no mouth, so she fits every language. She stands on a floor of rings that ripples with the sound.

The rings carry through the whole product:

| Where | What the rings mean |
|---|---|
| A voice | Every voice has its own Bia: seven colours and seven widths. Low voices are wide at the base, high voices are slim |
| Cloning | Bia sleeps, uncoloured. Rings fill as you talk, and she wakes at seven |
| Plans | Each plan is a tower. One ring is 20,000 credits |
| Credits left | The same tower, with the used rings faded |

| State | Movement | Where |
|---|---|---|
| Idle | Slow breathing, a blink now and then | Home, empty screens |
| Listening | Leans in, floor ripples move inward | Recording |
| Thinking | Sways, a hand on the chin | Audio being made |
| Speaking | Rings swell with the sound, floor ripples outward | Playing |
| Happy | A hop, hands up, smiling eyes | Clone ready, payment done |
| Oops | Rings slump, eyes down | Errors |

**How it's built:** in code with three.js, not a downloaded model. One canvas moves between screens, stops when off screen, and also renders the portrait of each voice. A flat drawing shows until 3D has painted its first frame, and stays if 3D isn't available. With reduced motion on, she holds a still pose. She is decorative, so screen readers skip her.

## Colour

| Name | Value | Used for |
|---|---|---|
| Tangerine | `#FF7A1A` | The main button, Bia, progress |
| Bubblegum | `#FFB8D4` | Bia's home ground |
| Mango | `#FFC22E` | Highlights, the word being spoken, second colour field |
| Plum | `#2A1633` | All text, dark buttons |
| Lagoon | `#2FB5AC` | Voices only |
| Berry | `#D4246A` | Voices only |

| Role | Light | Dark |
|---|---|---|
| Page | `#FFFFFF` | `#1B0B20` |
| Panel | `#FFEEF3` | `#2C1535` |
| Raised | `#FFFFFF` | `#3A1E45` |
| Text | `#2A1633` | `#FFF1E8` |
| Quiet text | `#68526E` | `#CDB7D2` |
| Input border | `#8E7893` | `#9C84A3` |
| Link | `#B23F00` | `#FFA05C` |
| Good | `#0B7A4B` | `#7ADCAE` |
| Bad | `#C4153F` | `#FF9BAC` |
| Hero | `#FFB8D4` | `#7A1B52` |

| Pair | Contrast (4.5 needed) |
|---|---|
| Plum on white | 16.6 |
| Plum on bubblegum | 10.3 |
| Plum on tangerine | 6.3 |
| Plum on mango | 10.3 |
| Quiet text on panel | 6.2 |
| Link on panel | 5.2 |
| Dark: cream on page | 17.0 |
| Dark: cream on hero | 9.0 |
| Dark: quiet text on panel | 8.9 |

White on tangerine is only 2.6, so **it is never used**. Colour never carries meaning alone: every status also has an icon and a word.

## Type

| Use | Font | Size |
|---|---|---|
| The name | Modak, and nowhere else | 30 to full width |
| Page title | Anek Devanagari 800, slightly wide | 42 to 80 |
| Section title | Anek Devanagari 800, slightly wide | 34 to 62 |
| The script | Anek Devanagari 600 | 24 to 36 |
| Body | Anek Devanagari 400 | 17 / 26 |
| Buttons | Anek Devanagari 700 | 16 to 18 |

Both fonts cover Devanagari and Latin, so Hindi looks as considered as English. Anek sits high in its line, so button labels get about 6px more padding above than below.

## Space and shape

- Fully round means you can press it. Large soft corners (28 to 36) hold a scene. Fields sit in between (16).
- Content is 1240 wide at most, with 16 at the edges on phones.
- Touch targets are at least 44 high.
- Layout changes at 1080 and 899. Below 899 the side menu becomes a bottom bar.

## The studio

The front page, sign-in and unlock are big and playful. The studio is a tool people work in for hours, so it is calm and dense (`web/ui/app.css`):

- The look follows [Studio Admin](https://github.com/arhamkhnz/next-shadcn-admin-dashboard) by Mohammed Arham Khan (MIT): black, white and greys, thin lines, light text. None of its code is copied.
- A bar on top (`web/ui/shell.tsx`) folds the menu to its icons, opens the search and switches light and dark. The width and the colours are remembered.
- A grouped menu on the left, with "New script" first: Create, Voices, Manage. Credits and the account sit at its foot. Phones get five tabs, and the rest under More.
- Every screen is a `View`: its name and main action on top, the work below. A page scrolls whole; the editor and anything with a side panel scroll in parts. Settings and details open in a panel on the right.
- Text is Geist at 14px, with Anek for Devanagari and Geist Mono for code. Corners are 8 on what you press and 12 on cards. The one main action is black, or white in the dark. Orange is only for charts and credits.
- Numbers sit in cards (`web/ui/metric.tsx`) and time runs in one wide chart (`web/ui/area.tsx`), which a mouse, a finger and the arrow keys can all read.
- Lists are rows inside one card, with search, filters and tabs. Pressing a voice's picture plays it, and pressing its name opens its details.
- Bia is the picture of every voice, listens while someone records, and says hello in a new voice. She never takes the place of work.
- ⌘K or Ctrl K, or Search in the menu, finds any screen, voice or earlier piece of work. Choosing work puts it back into the editor. It is one part (`web/ui/finder.tsx`), shared with the admin panel.
- Filters and search live in the address (`web/ui/filters.tsx`), so a view survives a reload and can be shared. History is grouped by day.
- Words are the ones people know from other voice tools: Text to speech, Clone a voice, History, Generate.

## Screens

| Screen | Contents, in order | Empty state |
|---|---|---|
| Home (public) | Bia speaking, six voices to try, how it works, languages, three ways to use it, plans, questions | |
| Sign in | Telegram; Google when switched on; email link later | |
| Choose a plan | Three towers, "I have an access code" | |
| Speak | Script, starters, feeling, speed, cost and button; Bia and the voice picker; player | A sample line, ready to play |
| Voices | Search, language, yours, favourites, cards that play | "Clone your first voice" |
| Clone | Read aloud, consent, name and colours, listen | |
| Library | Play, edit, remove with undo | "Things you make appear here" |
| Transcribe | Choose or record, text, read it back | |
| API keys | Usage, quick start, keys, revoke | "Create a key" |
| Plan | Credits left, change, cancel, invoices | |
| Pronunciation | Word, how to say it, listen | One example |
| Admin | Overview, customers, payments, access codes, Cartesia, activity, team | |

The preview doesn't show sign in, plan checkout, pronunciation or admin. They use the same parts.

## The admin panel

The studio's frame and colours, with denser tables (`web/ui/admin/`). Its patterns come from the panels people already know:

- **What needs someone comes first.** The overview opens with problems, or one line that says there are none. Four numbers follow, then the chart of credits used.
- **Room to sell is a row of marks**, filled as credits are promised, and orange when it is nearly full.
- **Filters sit above the table and live in the address**, so a view can be shared and reloaded. On phones each row becomes a card.
- **One customer:** money and work on the left, facts and history on the right. The likely action is the one filled button, and the rest are under More with the dangerous ones last.
- **Dangerous things ask first**, say what will happen in plain words, name the amount on the button and want a reason.
- **⌘K or Ctrl K** finds any screen or customer, with the same window as the studio.

## Main flows

**Speak:** type, press "Speak it", and the words light up as they are said. Where each word falls is worked out from its length and the pauses, so it is close, not exact. The result lands in the player and the library.

**Clone a voice**
1. Read a paragraph for ten seconds. The meter says "Good" or "Too noisy", and the rings fill.
2. Say whose voice it is, then read the consent sentence.
3. Name it and choose its colours. Bia speaks the first line in the new voice.

**Run out of credits:** the text stays put, the button becomes "See plans", and nothing is lost.

**Feelings are English only.** Cartesia supports emotion tags for English and calls them experimental. In other languages the feeling buttons are switched off with one line saying why.

## Components

Native dialogs, popovers and form controls supply the accessible behaviour. We style them and build these ourselves: Bia, voice card, voice picker, script with word highlighting, player, recorder, ring tower, credit meter, usage chart, key row.

## Motion

- Bia breathes. Everything else moves only when touched or when there is sound. Nothing slides in on scroll.
- Changing section uses the browser's view transitions, and focus moves to the new page's title.
- Reduced motion turns all of it off.

## Quality bar

WCAG 2.2 AA, full keyboard use, works at 360 wide, and Largest Contentful Paint under 2.5 seconds on a mid-range phone.
