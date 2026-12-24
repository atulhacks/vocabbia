"use client";
import { useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { type ReactNode, useCallback, useEffect, useRef, useState } from "react";
import { ask, say, send, useMe, useVoices, type Voice } from "@/lib/api";
import { spoken } from "@/lib/languages";
import { look } from "@/lib/looks";
import { type Heard, type Recorder, record, toWav } from "@/lib/recorder";
import { play, unlock, useSound } from "@/lib/sound";
import { BiaStage } from "../bia";
import type { Mood } from "../bia-3d";
import { Icon } from "../icons";
import { Trouble, Words } from "../parts";
import { useDesk, WithPlan } from "../studio";
import { Colours } from "./voices";

const ENOUGH = 12; // Seconds of talking. The API needs ten, and pauses do not count here.
const LONGEST = 58;
const RATE = 44_100;

const PASSAGES: Record<string, string> = {
  en: "The morning market opens before the sun does. Someone is stacking oranges, someone is singing, and the tea is already too hot to drink. I like it best when it rains a little, and everybody runs, laughing, for the same small roof.",
  hi: "सुबह का बाज़ार सूरज से पहले खुल जाता है। कोई संतरे सजा रहा है, कोई गुनगुना रहा है, और चाय इतनी गरम है कि पी नहीं जाती। मुझे सबसे अच्छा तब लगता है जब हल्की बारिश होती है, और सब हँसते हुए एक ही छोटी छत की ओर भागते हैं।",
};
const CONSENT: Record<string, string> = {
  en: "I agree to Vocabbia making a copy of my voice.",
  hi: "मैं सहमत हूँ कि वोकैबिया मेरी आवाज़ की एक कॉपी बनाए।",
};
const HELLO: Record<string, (name: string) => string> = {
  en: (name) => `Hi, I’m ${name}. This is what I sound like now.`,
  hi: (name) => `नमस्ते, मैं ${name} हूँ। अब मेरी आवाज़ ऐसी सुनाई देती है।`,
};
/** Must match ConsentStatement in the backend, which stores the words each person agreed to. */
const STATEMENT =
  "I am the person speaking in this recording, or I have their clear permission. I agree to Vocabbia making a copy of this voice, and I will not use it to deceive or harm anyone.";

interface Screen {
  fill: number;
  mood: Mood;
  says: string;
}

export const Clone = () => (
  <WithPlan>
    <Steps />
  </WithPlan>
);

function Steps() {
  const [step, setStep] = useState(1);
  const [clip, setClip] = useState<Blob>();
  const [consent, setConsent] = useState<Blob>();
  const [owner, setOwner] = useState({ who: "", name: "" });
  const [language, setLanguage] = useState("en");
  const [colours, setColours] = useState("tangerine");
  const [voice, setVoice] = useState<Voice>();
  const [screen, setScreen] = useState<Screen>({ fill: 0, mood: "idle", says: "" });
  const { data: me } = useMe();
  const mine = useVoices({ owner: "mine", limit: 100 }).data?.pages[0]?.items.length ?? 0;
  const room = me?.plan?.max_voices ?? 1;
  const top = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const home = navigator.languages.map((l) => l.slice(0, 2)).find((l) => l in PASSAGES);
    if (home) setLanguage(home);
  }, []);
  useEffect(() => {
    if (step === 1) return;
    top.current?.querySelector("h1")?.focus();
    top.current?.scrollIntoView({ block: "nearest" });
  }, [step]);
  const show = useCallback(
    (next: Partial<Screen>) => setScreen((now) => ({ ...now, ...next })),
    [],
  );

  if (mine >= room && !voice)
    return (
      <div className="page">
        <h1>Your voices are full</h1>
        <p className="lead">
          Your plan has room for {room}. Delete one you don’t need, and come back to copy another.
        </p>
        <Link href="/voices" className="btn main justify-self-start">
          See my voices
        </Link>
      </div>
    );

  return (
    <div className="clone">
      <div className="booth">
        <BiaStage
          asleep
          ground="#FFB8D4"
          look={look(colours)}
          mood={screen.mood}
          fill={screen.fill}
          near={10.4}
          aim={1.25}
        />
        <p className="says" aria-live="polite">
          {screen.says}
        </p>
      </div>
      <div className="clone-steps" ref={top}>
        {!voice && (
          <div className="dots">
            {[1, 2, 3].map((i) => (
              <i key={i} className={i <= step ? "on" : ""} />
            ))}
            <span>Step {step} of 3</span>
          </div>
        )}
        {voice ? (
          <Ready voice={voice} show={show} />
        ) : step === 1 ? (
          <Listen
            language={language}
            setLanguage={setLanguage}
            show={show}
            next={(blob) => {
              setClip(blob);
              setStep(2);
            }}
          />
        ) : step === 2 ? (
          <Agree
            language={language}
            owner={owner}
            setOwner={setOwner}
            show={show}
            back={() => setStep(1)}
            next={(blob) => {
              setConsent(blob);
              setStep(3);
            }}
          />
        ) : (
          <Name
            {...{ clip, consent, owner, language, colours, setColours, show }}
            back={() => setStep(2)}
            done={setVoice}
          />
        )}
      </div>
    </div>
  );
}

const quiet: Heard = { seconds: 0, talking: 0, level: 0, verdict: "waiting" };

/** Records until enough was said, or until the button is pressed. */
function useRecorder(until: number, done: (blob: Blob, heard: Heard) => void) {
  const [on, setOn] = useState<"" | "asking" | "recording" | "saving">("");
  const [heard, setHeard] = useState(quiet);
  const [problem, setProblem] = useState("");
  const recorder = useRef<Recorder>(undefined);
  const last = useRef(quiet);
  const finish = useRef(done);
  finish.current = done;
  const gone = useRef(false);

  const stop = useCallback(async () => {
    const now = recorder.current;
    if (!now) return;
    recorder.current = undefined;
    setOn("saving");
    const blob = await now.finish();
    if (gone.current) return;
    setOn("");
    finish.current(blob, last.current);
  }, []);
  useEffect(() => {
    gone.current = false;
    return () => {
      gone.current = true;
      recorder.current?.cancel();
      recorder.current = undefined;
    };
  }, []);

  const start = async () => {
    setProblem("");
    setHeard(quiet);
    last.current = quiet;
    setOn("asking");
    try {
      const started = await record((now) => {
        last.current = now;
        setHeard(now);
        if (now.talking >= until || now.seconds >= LONGEST) void stop();
      });
      if (gone.current) return started.cancel();
      recorder.current = started;
      setOn("recording");
    } catch (error) {
      setOn("");
      setProblem(say(error));
    }
  };
  return { on, heard, problem, setProblem, start, stop };
}

function Level({ heard, children }: { heard: Heard; children: ReactNode }) {
  return (
    <div className="level">
      <span className="track" aria-hidden="true">
        <i style={{ transform: `scaleX(${heard.level})` }} />
      </span>
      <span
        role="status"
        className={`state ${heard.verdict === "good" ? "good" : heard.verdict === "waiting" ? "" : "bad"}`}
      >
        {heard.verdict !== "waiting" && <Icon name={heard.verdict === "good" ? "check" : "warn"} />}
        {children}
      </span>
    </div>
  );
}
const VERDICT = {
  waiting: "Listening…",
  good: "Good, keep going",
  quiet: "Too quiet. Come closer",
  noisy: "Too noisy. Find a calmer spot",
};

function Listen({
  language,
  setLanguage,
  show,
  next,
}: {
  language: string;
  setLanguage: (code: string) => void;
  show: (next: Partial<Screen>) => void;
  next: (clip: Blob) => void;
}) {
  const [clip, setClip] = useState<Blob>();
  const [busy, setBusy] = useState(false);
  const picker = useRef<HTMLInputElement>(null);
  const passage = PASSAGES[language];

  const keep = async (blob: Blob) => {
    setBusy(true);
    try {
      const { file, seconds } = await toWav(blob, RATE);
      if (seconds && (seconds < 10 || seconds > 60)) {
        setProblem(
          seconds < 10
            ? `That’s only ${Math.floor(seconds)} seconds. Bia needs at least ten.`
            : "That’s longer than a minute. Choose a shorter piece, up to 60 seconds.",
        );
        show({
          fill: 0,
          mood: "oops",
          says: seconds < 10 ? "I need to hear a bit more." : "Phew, that was long!",
        });
        return;
      }
      setClip(file);
      show({ fill: 7, mood: "happy", says: "Got it. I know how you sound!" });
    } catch (error) {
      setProblem(say(error));
      show({ fill: 0, mood: "oops", says: "Hmm, I can’t open that one." });
    } finally {
      setBusy(false);
    }
  };
  const mic = useRecorder(ENOUGH, (blob) => void keep(blob));
  const { on, heard, problem, setProblem } = mic;
  const rings = on === "recording" ? Math.min(6, Math.floor((heard.talking / ENOUGH) * 7)) : 0;

  useEffect(
    () => show({ fill: 0, mood: "idle", says: "Shh, Bia is asleep. Talk to wake her up." }),
    [show],
  );
  useEffect(() => {
    if (on !== "recording") return;
    show({
      mood: "listening",
      fill: rings,
      says: rings ? `${rings} of 7 rings` : "I’m listening…",
    });
  }, [on, rings, show]);

  return (
    <>
      <h1 tabIndex={-1}>{passage ? "Read this out loud" : "Talk about your day"}</h1>
      {passage ? (
        <p className="passage" lang={language}>
          <Words
            text={passage}
            at={clip ? 1 : on === "recording" ? heard.talking / (ENOUGH + 2) : 0}
          />
        </p>
      ) : (
        <p className="passage">
          Say anything you like in this language, in your normal voice, for about fifteen seconds.
        </p>
      )}
      {on === "recording" && <Level heard={heard}>{VERDICT[heard.verdict]}</Level>}
      <Trouble>{problem}</Trouble>
      {clip ? (
        <div className="row">
          <button type="button" className="btn main" onClick={() => next(clip)}>
            Continue
          </button>
          <button
            type="button"
            className="btn ghost"
            onClick={() => {
              setClip(undefined);
              void mic.start();
            }}
          >
            Record again
          </button>
        </div>
      ) : on === "recording" ? (
        <button type="button" className="btn dark justify-self-start" onClick={mic.stop}>
          <Icon name="stop" />
          Stop
        </button>
      ) : (
        <>
          <label className="knob max-w-[320px]">
            <span className="label">The language I’m speaking</span>
            <select
              className="field"
              value={language}
              onChange={(e) => setLanguage(e.target.value)}
            >
              {spoken.map((l) => (
                <option key={l.code} value={l.code}>
                  {l.name}
                </option>
              ))}
            </select>
          </label>
          <div className="row">
            <button type="button" className="btn main" disabled={!!on || busy} onClick={mic.start}>
              {on === "asking"
                ? "Allow the microphone…"
                : busy || on === "saving"
                  ? "One moment…"
                  : "Start recording"}
            </button>
            <button
              type="button"
              className="btn ghost"
              disabled={!!on || busy}
              onClick={() => picker.current?.click()}
            >
              Use a recording
            </button>
            <input
              ref={picker}
              type="file"
              hidden
              accept="audio/*,.m4a,.ogg,.oga,.flac"
              onChange={(e) => {
                const file = e.target.files?.[0];
                e.target.value = "";
                setProblem("");
                if (file) void keep(file);
              }}
            />
          </div>
          <p className="hint">
            Your browser will ask to use the microphone. It’s only on while you record. Pick a quiet
            room for the best copy.
          </p>
        </>
      )}
    </>
  );
}

function Agree({
  language,
  owner,
  setOwner,
  show,
  back,
  next,
}: {
  language: string;
  owner: { who: string; name: string };
  setOwner: (owner: { who: string; name: string }) => void;
  show: (next: Partial<Screen>) => void;
  back: () => void;
  next: (consent?: Blob) => void;
}) {
  const [agreed, setAgreed] = useState(false);
  const mic = useRecorder(5, async (blob, heard) => {
    if (heard.talking < 1) {
      mic.setProblem("Bia didn’t hear anything. Please say the sentence again.");
      show({ mood: "idle" });
      return;
    }
    next((await toWav(blob, RATE).catch(() => null))?.file);
  });
  useEffect(
    () => show({ fill: 7, mood: "idle", says: "Your voice is yours, so I always ask." }),
    [show],
  );
  const sentence = CONSENT[language] ?? (CONSENT.en as string);
  const ready = agreed && !!owner.who && !!owner.name.trim();
  const recording = mic.on === "recording";
  return (
    <>
      <h1 tabIndex={-1}>Whose voice is this?</h1>
      <div className="opts" role="radiogroup" aria-label="Whose voice is this?">
        {[
          ["self", "It’s mine"],
          ["other_with_permission", "Someone else’s, and they agreed"],
        ].map(([id, name]) => (
          <label key={id} className="opt">
            <input
              type="radio"
              name="who"
              checked={owner.who === id}
              onChange={() => setOwner({ ...owner, who: id as string })}
            />
            {name}
          </label>
        ))}
      </div>
      <label className="knob max-w-[420px]">
        <span className="label">
          {owner.who === "other_with_permission" ? "Their name" : "Your name"}
        </span>
        <input
          className="field"
          value={owner.name}
          maxLength={60}
          autoComplete={owner.who === "self" ? "name" : "off"}
          onChange={(e) => setOwner({ ...owner, name: e.target.value })}
        />
      </label>
      <label className="opt">
        <input type="checkbox" checked={agreed} onChange={(e) => setAgreed(e.target.checked)} />
        <span className="font-normal">{STATEMENT}</span>
      </label>
      {ready && (
        <div className="knob">
          <span className="label">
            {owner.who === "self" ? "Now say this out loud" : "Now ask them to say this out loud"}
          </span>
          <p className="passage" lang={CONSENT[language] ? language : "en"}>
            <Words text={sentence} at={recording ? mic.heard.talking / 4 : 0} />
          </p>
          {recording && <Level heard={mic.heard}>{VERDICT[mic.heard.verdict]}</Level>}
        </div>
      )}
      <Trouble>{mic.problem}</Trouble>
      <div className="row">
        {recording ? (
          <button type="button" className="btn dark" onClick={mic.stop}>
            <Icon name="stop" />
            Done
          </button>
        ) : (
          <>
            <button
              type="button"
              className="btn main"
              disabled={!ready || !!mic.on}
              onClick={() => {
                show({ mood: "listening" });
                void mic.start();
              }}
            >
              {mic.on ? "One moment…" : "Record it"}
            </button>
            <button type="button" className="btn ghost" onClick={back}>
              Back
            </button>
            {ready && (
              <button type="button" className="chip" onClick={() => next(undefined)}>
                I can’t record it now
              </button>
            )}
          </>
        )}
      </div>
    </>
  );
}

function Name({
  clip,
  consent,
  owner,
  language,
  colours,
  setColours,
  show,
  back,
  done,
}: {
  clip?: Blob;
  consent?: Blob;
  owner: { who: string; name: string };
  language: string;
  colours: string;
  setColours: (id: string) => void;
  show: (next: Partial<Screen>) => void;
  back: () => void;
  done: (voice: Voice) => void;
}) {
  const [name, setName] = useState(owner.name.trim());
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const client = useQueryClient();
  const { change } = useDesk();
  useEffect(() => show({ mood: "happy", says: "Thank you! Now make me look like you." }), [show]);

  const save = async () => {
    if (!clip) return;
    unlock(); // The new voice speaks by itself in a moment.
    setBusy(true);
    setProblem("");
    show({ mood: "thinking", says: "Learning how you sound…" });
    const form = new FormData();
    const fields = {
      name: name.trim(),
      language,
      speaker: owner.who,
      speaker_name: owner.name.trim(),
      look: colours,
      consent: "true",
    };
    for (const [field, value] of Object.entries(fields)) form.set(field, value);
    form.set("audio", clip, "voice.wav");
    if (consent) form.set("consent_audio", consent, "consent.wav");
    try {
      const voice = (await (await send("POST", "/voices/clone", form)).json()) as Voice;
      change({ voice: voice.id });
      done(voice);
      void client.invalidateQueries({ queryKey: ["voices"] });
    } catch (error) {
      setProblem(say(error));
      show({ mood: "oops", says: "That didn’t work." });
      setBusy(false);
    }
  };
  return (
    <form
      className="grid gap-[22px]"
      onSubmit={(e) => {
        e.preventDefault();
        void save();
      }}
    >
      <h1 tabIndex={-1}>Give it a name</h1>
      <label className="knob max-w-[420px]">
        <span className="label">Name</span>
        <input
          className="field"
          value={name}
          maxLength={60}
          required
          onChange={(e) => setName(e.target.value)}
        />
      </label>
      <div className="knob">
        <span className="label">Colours</span>
        <Colours value={colours} choose={setColours} />
      </div>
      <Trouble>{problem}</Trouble>
      <div className="row">
        <button type="submit" className="btn main" disabled={busy || !name.trim()}>
          {busy ? "Making your voice…" : "Save my voice"}
        </button>
        <button type="button" className="btn ghost" disabled={busy} onClick={back}>
          Back
        </button>
      </div>
      <p className="hint">Saving is free. The first hello uses about 50 credits.</p>
    </form>
  );
}

function Ready({ voice, show }: { voice: Voice; show: (next: Partial<Screen>) => void }) {
  const [problem, setProblem] = useState("");
  const [file, setFile] = useState<Blob>();
  const router = useRouter();
  const client = useQueryClient();
  const sound = useSound();
  const talking = sound.playing && sound.id === voice.id;
  const language = HELLO[voice.language] ? voice.language : "en";
  const line = (HELLO[language] as (name: string) => string)(voice.name);
  const begun = useRef(false);

  const hello = useCallback(async () => {
    setProblem("");
    show({ mood: "thinking", says: "Here I come…" });
    try {
      const answer = await ask("/api/v1/speech", {
        method: "POST",
        headers: { "Content-Type": "application/json", "Idempotency-Key": `hello-${voice.id}` },
        body: JSON.stringify({ voice_id: voice.id, text: line, language }),
      });
      const blob = await answer.blob();
      setFile(blob);
      void client.invalidateQueries({ queryKey: ["me"] });
      void client.invalidateQueries({ queryKey: ["jobs"] });
      show({ says: line });
      await play(voice.id, blob);
    } catch (error) {
      setProblem(say(error));
      show({ mood: "oops", says: "I lost my voice for a moment." });
    }
  }, [voice.id, line, language, show, client]);
  useEffect(() => {
    if (begun.current) return;
    begun.current = true;
    void hello();
  }, [hello]);
  useEffect(() => {
    if (file) show({ mood: talking ? "speaking" : "happy" });
  }, [file, talking, show]);

  return (
    <>
      <h1 tabIndex={-1}>{voice.name} is ready</h1>
      <p className="lead">It’s saved in Voices. Only you can use it.</p>
      <Trouble>{problem}</Trouble>
      <div className="row">
        <button type="button" className="btn main" onClick={() => router.push("/speak")}>
          Use it now
        </button>
        <button
          type="button"
          className="btn ghost"
          onClick={() => (file ? void play(voice.id, file) : void hello())}
        >
          {file ? "Hear it again" : "Hear it"}
        </button>
      </div>
    </>
  );
}
