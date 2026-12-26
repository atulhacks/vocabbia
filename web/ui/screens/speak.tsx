"use client";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import {
  ask,
  get,
  type Job,
  type Page,
  Problem,
  say,
  useJobs,
  useMe,
  useVoice,
  type Voice,
  voicesPath,
} from "@/lib/api";
import {
  count,
  guess,
  languageName,
  number,
  placeName,
  spoken,
  spokenWords,
} from "@/lib/languages";
import { lookOf } from "@/lib/looks";
import { play, stop, unlock, useSound } from "@/lib/sound";
import { Portrait } from "../bia";
import { useOwnFilters } from "../filters";
import { Icon } from "../icons";
import { PlayButton, Track, Trouble, Words } from "../parts";
import { useDesk, View, WithPlan } from "../studio";
import { about, Browse, NO_FILTERS } from "../voices";

const LIVE = 5000; // Longer scripts are made in the background.
const EXAMPLES = [
  [
    "Order update",
    "Good morning! Your parcel is out for delivery, and it should reach you before lunch.",
  ],
  [
    "Bedtime story",
    "The moon leaned in at the window. “One more story,” it whispered, “and then we both sleep.”",
  ],
  ["Hindi", "नमस्ते! आज की ताज़ा मिठाइयाँ तैयार हैं। जल्दी आइए।"],
] as const;
const COMMON =
  "neutral happy excited calm curious sympathetic surprised confident sad angry scared sarcastic".split(
    " ",
  );
const EMOTIONS =
  "enthusiastic elated euphoric triumphant amazed flirtatious content peaceful serene grateful affectionate trust anticipation mysterious mad outraged frustrated agitated threatened disgusted contempt envious ironic dejected melancholic disappointed hurt guilty bored tired rejected nostalgic wistful apologetic hesitant insecure confused resigned anxious panicked alarmed proud distant skeptical contemplative determined"
    .split(" ")
    .sort();
const named = (word: string) => word.charAt(0).toUpperCase() + word.slice(1);

/** What a voice can do in the middle of a script. The dots are replaced by the selected words. */
const MOMENTS = [
  ["Pause", '<break time="1s"/>'],
  ["Laugh", "[laughter]"],
  ["Spell out", "<spell>…</spell>"],
] as const;

export const Speak = () => (
  <WithPlan>
    <Desk />
  </WithPlan>
);

/** Until someone picks a voice: their own, or a saved one, or one that suits their language. */
const useFirstVoice = () =>
  useQuery({
    queryKey: ["voices", "first"],
    queryFn: async () => {
      const home = navigator.languages.some((l) => l.startsWith("hi")) ? "hi" : "en";
      for (const q of [
        { owner: "mine" as const },
        { favourites: true },
        { owner: "library" as const, language: home },
      ]) {
        const [first] = (await get<Page<Voice>>(voicesPath({ ...q, limit: 1 }))).items;
        if (first) return first;
      }
      return null;
    },
  }).data ?? undefined;

interface Made {
  id: string;
  text: string;
  voice: string;
  source: string | Blob;
}

function Desk() {
  const {
    draft,
    voice: chosen,
    speed,
    volume,
    feeling,
    format,
    language: kept,
    model,
    plain,
    change,
    ready,
    toast,
  } = useDesk();
  const { data: me } = useMe();
  const client = useQueryClient();
  const sound = useSound();
  const known = useVoice(chosen);
  const first = useFirstVoice();
  const voice = known.data ?? (chosen && !known.error ? undefined : first);
  // An accent belongs to one voice. Another voice goes back to working out the language.
  const language =
    kept.includes("-") && voice && !voice.accents.some((a) => a.locale === kept) ? "" : kept;
  const [busy, setBusy] = useState("");
  const [problem, setProblem] = useState("");
  const [made, setMade] = useState<Made>();
  const [picking, setPicking] = useState(false);
  const [more, setMore] = useState(false); // Phones show only the voice until asked.
  const box = useRef<HTMLTextAreaElement>(null);
  const key = useRef({ for: "", key: "" });
  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);

  const recent = useJobs().data?.pages[0]?.items.find((j) => j.kind === "speech" && j.has_audio);
  const shown: Made | undefined =
    made ??
    (recent && {
      id: recent.id,
      text: recent.title,
      voice: "",
      source: `/api/v1/jobs/${recent.id}/audio`,
    });

  const text = draft.trim();
  const cost = count(draft);
  const own = voice?.language ?? "en";
  const guessed = guess(draft, own);
  const speaks = language || guessed;
  const credits = me?.credits.available ?? 0;
  const most = me?.plan?.max_characters_per_job ?? LIVE;
  const english = speaks.split("-")[0] === "en";
  const playing = sound.playing && sound.id === made?.id;
  const reading = playing && made?.text === text;
  const go = async () => {
    if (!voice || busy) return;
    unlock();
    setProblem("");
    setBusy("Generating…");
    const body = {
      voice_id: voice.id,
      text,
      language: speaks,
      speed,
      volume,
      format,
      model,
      ...(plain && { normalize: false }),
      ...(english && feeling ? { emotion: feeling } : {}),
    };
    // Trying again after a lost connection must not cost twice, so the same words keep their key.
    const same = JSON.stringify(body);
    if (key.current.for !== same) key.current = { for: same, key: crypto.randomUUID() };
    const post = (path: string) =>
      ask(path, {
        method: "POST",
        body: same,
        headers: { "Content-Type": "application/json", "Idempotency-Key": key.current.key },
      });
    try {
      let fresh: Made;
      if (cost <= LIVE) {
        const answer = await post("/api/v1/speech");
        const id = answer.headers.get("x-job-id") ?? crypto.randomUUID();
        const file = await answer.blob().catch(() => {
          throw new Problem(
            "The sound was cut off on its way. Press again: it won’t cost twice.",
            "cut",
          );
        });
        fresh = { id, text, voice: voice.name, source: file };
      } else {
        const job = (await (await post("/api/v1/speech/jobs")).json()) as Job;
        await finished(job.id, (done) => mounted.current && setBusy(done));
        fresh = { id: job.id, text, voice: voice.name, source: `/api/v1/jobs/${job.id}/audio` };
      }
      key.current = { for: "", key: "" };
      void client.invalidateQueries({ queryKey: ["me"] });
      void client.invalidateQueries({ queryKey: ["jobs"] });
      if (!mounted.current) return;
      setMade(fresh);
      setBusy("");
      await play(fresh.id, fresh.source);
    } catch (error) {
      if (!mounted.current) return;
      setBusy("");
      setProblem(say(error));
    }
  };

  const insert = (moment: string) => {
    const area = box.current;
    const [from, to] = area
      ? [area.selectionStart, area.selectionEnd]
      : [draft.length, draft.length];
    const words = draft.slice(from, to);
    const put = moment.replace("…", words || "ABC");
    const gap = from > 0 && !/\s$/.test(draft.slice(0, from)) && !words ? " " : "";
    change({ draft: `${draft.slice(0, from)}${gap}${put}${draft.slice(to)}` });
    setTimeout(() => {
      area?.focus();
      const end = from + gap.length + put.length;
      area?.setSelectionRange(end, end);
    });
  };

  const blocked = !cost || !voice || !!busy || cost > most || cost > credits;
  if (!ready) return null;
  return (
    <View
      title="Text to speech"
      actions={
        <Link href="/library" className="btn plain">
          <Icon name="clock" />
          History
        </Link>
      }
    >
      <div className="split">
        <div className="editor">
          <div className="paper">
            <textarea
              ref={box}
              aria-label="Script"
              placeholder="Type or paste your script…"
              dir="auto"
              value={draft}
              style={{ visibility: reading ? "hidden" : undefined }}
              onChange={(e) => {
                change({ draft: e.target.value });
                setProblem("");
              }}
              onKeyDown={(e) => {
                if (e.key !== "Enter" || !(e.metaKey || e.ctrlKey) || blocked) return;
                e.preventDefault();
                void go();
              }}
            />
            {reading && (
              // biome-ignore lint/a11y/noStaticElementInteractions lint/a11y/useKeyWithClickEvents: a shortcut. The Stop button does the same.
              <div
                className="read"
                dir="auto"
                onClick={() => {
                  stop();
                  setTimeout(() => box.current?.focus());
                }}
              >
                <Words text={spokenWords(made.text)} playing />
              </div>
            )}
          </div>
          {!text && (
            // biome-ignore lint/a11y/useSemanticElements: these are buttons, not form fields.
            <div className="starters" role="group" aria-label="Try an example">
              {EXAMPLES.map(([name, words]) => (
                <button
                  key={name}
                  type="button"
                  className="chip"
                  onClick={() => change({ draft: words })}
                >
                  {name}
                </button>
              ))}
            </div>
          )}
          <div>
            {text && (
              // biome-ignore lint/a11y/useSemanticElements: these are buttons, not form fields.
              <div className="starters" role="group" aria-label="Add to the script">
                {MOMENTS.map(([name, moment]) => (
                  <button
                    key={name}
                    type="button"
                    className="chip"
                    onMouseDown={(e) => e.preventDefault()} // Keeps the words selected.
                    onClick={() => insert(moment)}
                  >
                    {name}
                  </button>
                ))}
              </div>
            )}
            <div className="send">
              <Trouble>{problem}</Trouble>
              <span className="cost">
                {cost > most ? (
                  <>
                    <b>{number(cost)}</b> characters. Your plan allows {number(most)} at a time.
                  </>
                ) : cost > credits ? (
                  <>
                    Needs <b>{number(cost)}</b> credits. You have {number(credits)}.
                  </>
                ) : (
                  <>
                    <b>{number(cost)}</b> / {number(most)} characters
                  </>
                )}
              </span>
              {draft && (
                <button
                  type="button"
                  className="btn plain"
                  onClick={() => {
                    const before = draft;
                    change({ draft: "" });
                    toast("Script cleared.", () => change({ draft: before }));
                    box.current?.focus();
                  }}
                >
                  Clear
                </button>
              )}
              <button type="button" className="btn main" disabled={blocked} onClick={go}>
                {busy || "Generate"}
              </button>
            </div>
            {shown && (
              <div className="player">
                <PlayButton id={shown.id} source={shown.source} name="the latest audio" />
                <div className="about">
                  <span className="clip" dir="auto">
                    {spokenWords(shown.text)}
                  </span>
                  <small>{shown.voice || "Latest audio"}</small>
                </div>
                <Track id={shown.id} />
                <a
                  className="tap"
                  href={`/api/v1/jobs/${shown.id}/audio`}
                  download={`vocabbia-${shown.id.slice(-6)}`}
                  aria-label="Download"
                  title="Download"
                >
                  <Icon name="down" />
                </a>
              </div>
            )}
          </div>
        </div>

        <aside className="aside first" aria-label="Settings">
          <div className="knob">
            <span className="label">Voice</span>
            <button type="button" className="choose" onClick={() => setPicking(true)}>
              {voice && <Portrait look={lookOf(voice)} className="face" />}
              <span className="grow">
                <span className="clip font-semibold">{voice?.name ?? "Choose a voice"}</span>
                {voice && <small className="clip">{about(voice)}</small>}
              </span>
              <Icon name="open" />
            </button>
          </div>
          <button
            type="button"
            className="btn ghost rest-open"
            aria-expanded={more}
            onClick={() => setMore(!more)}
          >
            <Icon name="gear" />
            {more ? "Hide settings" : "Language, emotion, speed and model"}
          </button>
          <div className={`rest ${more ? "open" : ""}`}>
            <label className="knob">
              <span className="label">Language</span>
              <select
                className="field"
                value={language}
                onChange={(e) => change({ language: e.target.value })}
              >
                <option value="">Auto ({languageName(guessed)})</option>
                {voice && voice.accents.length > 1 && (
                  <optgroup label={`${voice.name} is native in`}>
                    {voice.accents.map((a) => (
                      <option key={a.locale} value={a.locale}>
                        {placeName(a.locale)}
                      </option>
                    ))}
                  </optgroup>
                )}
                <optgroup label="All languages">
                  {spoken.map((l) => (
                    <option key={l.code} value={l.code}>
                      {l.name}
                    </option>
                  ))}
                </optgroup>
              </select>
            </label>
            <label className="knob">
              <span className="label">Emotion</span>
              <select
                className="field"
                value={english ? feeling : ""}
                disabled={!english}
                onChange={(e) => change({ feeling: e.target.value })}
              >
                <option value="">Natural</option>
                {[["Common", COMMON] as const, ["More", EMOTIONS] as const].map(([label, all]) => (
                  <optgroup key={label} label={label}>
                    {all.map((id) => (
                      <option key={id} value={id}>
                        {named(id)}
                      </option>
                    ))}
                  </optgroup>
                ))}
              </select>
              {!english && <span className="hint">Works with English scripts only.</span>}
            </label>
            <Slider
              name="Speed"
              value={speed}
              least={0.6}
              most={1.5}
              set={(speed) => change({ speed })}
            />
            <Slider
              name="Volume"
              value={volume}
              least={0.5}
              most={2}
              set={(volume) => change({ volume })}
            />
            <label className="knob">
              <span className="label">Model</span>
              <select
                className="field"
                value={model}
                onChange={(e) => change({ model: e.target.value })}
              >
                <option value="3.6">3.6, newest and most natural</option>
                <option value="3.5">3.5</option>
                <option value="3">3</option>
              </select>
              {model !== "3.6" && ["or", "ur"].includes(speaks) && (
                <span className="hint">Only 3.6 speaks {languageName(speaks)}.</span>
              )}
            </label>
            <label className="opt">
              <input
                type="checkbox"
                checked={!plain}
                onChange={(e) => change({ plain: !e.target.checked })}
              />
              <span>Say numbers, dates and symbols as words</span>
            </label>
            <Link href="/words" className="btn ghost">
              <Icon name="words" />
              Pronunciation
            </Link>
            <label className="knob">
              <span className="label">File format</span>
              <select
                className="field"
                value={format}
                onChange={(e) => change({ format: e.target.value as "mp3" | "wav" })}
              >
                <option value="mp3">MP3, smaller file</option>
                <option value="wav">WAV, best quality</option>
              </select>
            </label>
            {(speed !== 1 ||
              volume !== 1 ||
              feeling ||
              format !== "mp3" ||
              language ||
              model !== "3.6" ||
              plain) && (
              <button
                type="button"
                className="btn plain justify-self-start"
                onClick={() =>
                  change({
                    speed: 1,
                    volume: 1,
                    feeling: "",
                    format: "mp3",
                    language: "",
                    model: "3.6",
                    plain: false,
                  })
                }
              >
                Reset settings
              </button>
            )}
          </div>
        </aside>
      </div>
      {picking && (
        <Pick
          chosen={voice?.id}
          pick={(v) => change({ voice: v.id })}
          close={() => setPicking(false)}
        />
      )}
    </View>
  );
}

function Slider({
  name,
  value,
  least,
  most,
  set,
}: {
  name: string;
  value: number;
  least: number;
  most: number;
  set: (value: number) => void;
}) {
  return (
    <label className="knob">
      <span className="label">
        {name} <output>{Number(value.toFixed(2))}×</output>
      </span>
      <input
        type="range"
        min={least}
        max={most}
        step="0.05"
        value={value}
        style={{ "--p": `${((value - least) / (most - least)) * 100}%` } as React.CSSProperties}
        onChange={(e) => set(Number(e.target.value))}
      />
    </label>
  );
}

function Pick({
  chosen,
  pick,
  close,
}: {
  chosen?: string;
  pick: (voice: Voice) => void;
  close: () => void;
}) {
  const filters = useOwnFilters(NO_FILTERS);
  const box = useRef<HTMLDialogElement>(null);
  useEffect(() => box.current?.showModal(), []);
  return (
    <dialog
      ref={box}
      className="window big"
      aria-labelledby="pick-title"
      onClose={() => {
        stop();
        close();
      }}
    >
      <div className="bar-top">
        <h2 id="pick-title">Choose a voice</h2>
        <button
          type="button"
          className="tap"
          aria-label="Close"
          onClick={() => box.current?.close()}
        >
          <Icon name="close" />
        </button>
      </div>
      <div className="scroll">
        <Browse
          filters={filters}
          chosen={chosen}
          open={(v) => {
            pick(v);
            box.current?.close();
          }}
          empty={
            <Link href="/clone" className="btn main">
              Clone a voice
            </Link>
          }
        />
      </div>
    </dialog>
  );
}

/** Waits for a long script. It carries on without us, so leaving the page loses nothing. */
async function finished(id: string, tell: (done: string) => void) {
  for (;;) {
    await new Promise((resolve) => setTimeout(resolve, 1500));
    const job = await get<Job>(`/jobs/${id}`);
    if (job.status === "succeeded") return;
    if (job.status === "failed" || job.status === "cancelled")
      throw new Problem(
        "This one didn’t work, so your credits came back. Please try again.",
        "failed",
      );
    const p = job.progress;
    tell(
      p
        ? `Part ${Math.min(p.parts_done + 1, p.parts_total)} of ${p.parts_total}…`
        : "Waiting for a turn…",
    );
  }
}
