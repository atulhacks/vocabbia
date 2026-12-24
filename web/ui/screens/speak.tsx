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
import { count, guess, languageName, number, spoken } from "@/lib/languages";
import { bia, lookOf } from "@/lib/looks";
import { play, stop, unlock, useSound } from "@/lib/sound";
import { BiaStage, Portrait } from "../bia";
import { Icon } from "../icons";
import { PlayButton, Track, Trouble, Words } from "../parts";
import { useDesk, WithPlan } from "../studio";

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
const FEELINGS = [
  ["", "Natural"],
  ["happy", "Happy"],
  ["excited", "Excited"],
  ["calm", "Calm"],
  ["curious", "Curious"],
  ["sad", "Sad"],
] as const;

export const Speak = () => (
  <WithPlan>
    <Desk />
  </WithPlan>
);

/** Your own voices first, then favourites, then a few that suit your language. */
function usePicks(current?: Voice) {
  const { data } = useQuery({
    queryKey: ["voices", "picks"],
    queryFn: async () => {
      const home = navigator.languages.some((l) => l.startsWith("hi")) ? "hi" : "en";
      const lists = await Promise.all(
        [
          { owner: "mine" as const, limit: 6 },
          { favourites: true, limit: 6 },
          { owner: "library" as const, language: home, limit: 6 },
          { owner: "library" as const, language: home === "hi" ? "en" : "hi", limit: 3 },
        ].map((q) => get<Page<Voice>>(voicesPath(q))),
      );
      return [...new Map(lists.flatMap((l) => l.items).map((v) => [v.id, v])).values()];
    },
  });
  if (current && data && !data.some((v) => v.id === current.id)) return [current, ...data];
  return data ?? [];
}

interface Made {
  id: string;
  text: string;
  voice: string;
  source: string | Blob;
}

function Desk() {
  const { draft, voice: chosen, speed, feeling, change, ready } = useDesk();
  const { data: me } = useMe();
  const client = useQueryClient();
  const sound = useSound();
  const known = useVoice(chosen);
  const picks = usePicks(known.data);
  const voice = known.data ?? (chosen && !known.error ? undefined : picks[0]);
  const [language, setLanguage] = useState("");
  const [busy, setBusy] = useState("");
  const [problem, setProblem] = useState("");
  const [made, setMade] = useState<Made>();
  const [cheer, setCheer] = useState(false);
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
  const english = speaks === "en";
  const playing = sound.playing && sound.id === made?.id;
  const reading = playing && made?.text === text;
  const mood = busy
    ? "thinking"
    : sound.playing
      ? "speaking"
      : problem
        ? "oops"
        : cheer
          ? "happy"
          : "idle";

  const go = async () => {
    if (!voice || busy) return;
    unlock();
    setProblem("");
    setBusy("Making it…");
    const body = {
      voice_id: voice.id,
      text,
      language: speaks,
      speed,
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
      if (await play(fresh.id, fresh.source)) {
        setCheer(true);
        setTimeout(() => setCheer(false), 1400);
      }
    } catch (error) {
      if (!mounted.current) return;
      setBusy("");
      setProblem(say(error));
    }
  };

  if (!ready) return null;
  return (
    <div className="speak">
      <div className="write">
        <h1>What should {voice?.name ?? "Bia"} say?</h1>
        <div className="script">
          <textarea
            ref={box}
            className={cost > 400 ? "long" : ""}
            aria-label="Words to speak"
            placeholder="Type anything here…"
            dir="auto"
            value={draft}
            style={{ visibility: reading ? "hidden" : undefined }}
            onChange={(e) => {
              change({ draft: e.target.value });
              setProblem("");
            }}
          />
          {reading && (
            // biome-ignore lint/a11y/noStaticElementInteractions lint/a11y/useKeyWithClickEvents: a shortcut. The Stop button does the same.
            <div
              className={`read ${cost > 400 ? "text-[20px]!" : ""}`}
              dir="auto"
              onClick={() => {
                stop();
                setTimeout(() => box.current?.focus());
              }}
            >
              <Words text={made.text} playing />
            </div>
          )}
        </div>
        {(!text || EXAMPLES.some(([, t]) => t === text)) && (
          // biome-ignore lint/a11y/useSemanticElements: these are buttons, not form fields.
          <div className="chips" role="group" aria-label="Try an example">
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
        <div className="knobs">
          <fieldset className="knob" disabled={!english}>
            <legend className="label mb-2">Feeling</legend>
            <div className="chips">
              {FEELINGS.map(([id, name]) => (
                <button
                  key={id}
                  type="button"
                  className="chip"
                  aria-pressed={(english ? feeling : "") === id}
                  onClick={() => change({ feeling: id })}
                >
                  {name}
                </button>
              ))}
            </div>
            {!english && (
              <span className="hint">
                Feelings only work in English for now. This is {languageName(speaks)}.
              </span>
            )}
          </fieldset>
          <div className="knob">
            <label className="knob">
              <span className="label">
                Speed <output>{speed === 1 ? "Normal" : `${speed.toFixed(1)}×`}</output>
              </span>
              <input
                type="range"
                min="0.6"
                max="1.5"
                step="0.1"
                value={speed}
                style={{ "--p": `${((speed - 0.6) / 0.9) * 100}%` } as React.CSSProperties}
                onChange={(e) => change({ speed: Number(e.target.value) })}
              />
            </label>
            <label className="knob">
              <span className="label">Language</span>
              <select
                className="field"
                value={language}
                onChange={(e) => setLanguage(e.target.value)}
              >
                <option value="">Auto ({languageName(guessed)})</option>
                {spoken.map((l) => (
                  <option key={l.code} value={l.code}>
                    {l.name}
                  </option>
                ))}
              </select>
            </label>
          </div>
        </div>
        <div className="contents">
          <Trouble>{problem}</Trouble>
          <div className="go-row">
            <p>
              {!cost ? (
                "Type something to begin"
              ) : cost > most ? (
                <>
                  That’s {number(cost)} letters. Your plan allows {number(most)} at a time.
                </>
              ) : cost > credits ? (
                <>
                  Needs {number(cost)} credits, and you have {number(credits)}
                </>
              ) : (
                <>
                  Uses <b>{number(cost)}</b> of your {number(credits)} credits
                </>
              )}
            </p>
            {cost > credits ? (
              <Link href="/plan" className="btn main">
                See my plan
              </Link>
            ) : (
              <button
                type="button"
                className="btn main"
                disabled={!cost || !voice || !!busy || cost > most}
                onClick={go}
              >
                {busy || "Speak it"}
              </button>
            )}
          </div>
        </div>
      </div>

      <Booth voice={voice} picks={picks} mood={mood} />

      {shown && (
        <div className="dock">
          <PlayButton id={shown.id} source={shown.source} name="the latest speech" />
          <div className="dock-text">
            <b className="clip" dir="auto">
              {shown.text}
            </b>
            <span>{shown.voice || "The last thing you made"}</span>
          </div>
          <Track id={shown.id} />
          <a
            className="round soft"
            href={`/api/v1/jobs/${shown.id}/audio`}
            download={`vocabbia-${shown.id.slice(-6)}.mp3`}
            aria-label="Save as MP3"
          >
            <Icon name="down" />
          </a>
        </div>
      )}
    </div>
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

function Booth({
  voice,
  picks,
  mood,
}: {
  voice?: Voice;
  picks: Voice[];
  mood: React.ComponentProps<typeof BiaStage>["mood"];
}) {
  const { change } = useDesk();
  const look = voice ? lookOf(voice) : bia;
  const [phone, setPhone] = useState(false);
  useEffect(() => {
    const small = matchMedia("(max-width: 899px)");
    const see = () => setPhone(small.matches);
    see();
    small.addEventListener("change", see);
    return () => small.removeEventListener("change", see);
  }, []);
  return (
    <div className="booth" style={{ background: look.ground }}>
      <BiaStage
        look={look}
        mood={mood}
        {...(phone ? { near: 12.4, aim: 0.95, shift: 0.17, from: 1 } : { near: 10.6, aim: 1.2 })}
      />
      <div className="booth-top">
        <b>{voice?.name}</b>
        {voice && (
          <span>{voice.owner === "mine" ? "Your voice" : languageName(voice.language)}</span>
        )}
      </div>
      {/* biome-ignore lint/a11y/useSemanticElements: these are buttons, not form fields. */}
      <div className="pick" role="group" aria-label="Voice">
        {picks.map((v) => (
          <button
            key={v.id}
            type="button"
            aria-pressed={v.id === voice?.id}
            aria-label={`${v.name}, ${languageName(v.language)}`}
            onClick={() => change({ voice: v.id })}
          >
            <Portrait look={lookOf(v)} />
          </button>
        ))}
        <Link href="/voices" className="all">
          All voices
        </Link>
      </div>
    </div>
  );
}
