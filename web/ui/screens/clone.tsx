"use client";
import { useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { type ReactNode, useCallback, useEffect, useRef, useState } from "react";
import { ask, say, send, useMe, useVoices, type Voice } from "@/lib/api";
import { clock, spoken } from "@/lib/languages";
import { lookOf } from "@/lib/looks";
import { type Heard, type Recorder, record, toWav } from "@/lib/recorder";
import { play, unlock, useSound } from "@/lib/sound";
import { BiaStage } from "../bia";
import { Icon } from "../icons";
import { PlayButton, Track, Trouble, Words } from "../parts";
import { useDesk, View, WithPlan } from "../studio";
import { Colours } from "./voices";

const ENOUGH = 12; // Seconds of talking. The API needs ten, and pauses do not count here.
const LONGEST = 58;
const RATE = 44_100;

const PASSAGES: Record<string, string> = {
  en: "The morning market opens before the sun does. Someone is stacking oranges, someone is singing, and the tea is already too hot to drink. I like it best when it rains a little, and everybody runs, laughing, for the same small roof.",
  hi: "सुबह का बाज़ार सूरज से पहले खुल जाता है। कोई संतरे सजा रहा है, कोई गुनगुना रहा है, और चाय इतनी गरम है कि पी नहीं जाती। मुझे सबसे अच्छा तब लगता है जब हल्की बारिश होती है, और सब हँसते हुए एक ही छोटी छत की ओर भागते हैं।",
};
const HELLO: Record<string, (name: string) => string> = {
  en: (name) => `Hi, I’m ${name}. This is what I sound like now.`,
  hi: (name) => `नमस्ते, मैं ${name} हूँ। अब मेरी आवाज़ ऐसी सुनाई देती है।`,
};
/** Must match ConsentStatement in the backend, which stores the words each person agreed to. */
const STATEMENT =
  "I am the person speaking in this recording, or I have their clear permission. I agree to Vocabbia making a copy of this voice, and I will not use it to deceive or harm anyone.";

interface Clip {
  file: Blob;
  seconds: number;
  name: string;
}
const STEPS = ["Add audio", "Details", "Try it"];

export const Clone = () => (
  <WithPlan>
    <Steps />
  </WithPlan>
);

function Steps() {
  const [step, setStep] = useState(1);
  const [clip, setClip] = useState<Clip>();
  const [language, setLanguage] = useState("en");
  const [voice, setVoice] = useState<Voice>();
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
    top.current?.querySelector("h2")?.focus();
    top.current?.scrollIntoView({ block: "nearest" });
  }, [step]);

  return (
    <View title="Clone a voice">
      <div className="work">
        <div className="col thin" ref={top}>
          {mine >= room && !voice ? (
            <>
              <h2 className="title">Your voices are full</h2>
              <p className="lead">
                Your plan has room for {room}. Delete one you don’t need, then come back.
              </p>
              <Link href="/voices" className="btn main justify-self-start">
                Open Voice library
              </Link>
            </>
          ) : (
            <>
              <p className="stepline">
                Step {step} of 3: {STEPS[step - 1]}
              </p>
              {step === 3 && voice ? (
                <Ready
                  voice={voice}
                  again={() => {
                    setVoice(undefined);
                    setClip(undefined);
                    setStep(1);
                  }}
                />
              ) : step === 2 && clip ? (
                <Details
                  {...{ clip, language }}
                  back={() => setStep(1)}
                  done={(made) => {
                    setVoice(made);
                    setStep(3);
                  }}
                />
              ) : (
                <Add {...{ clip, setClip, language, setLanguage }} next={() => setStep(2)} />
              )}
            </>
          )}
        </div>
      </div>
    </View>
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
  good: "Sounds good",
  quiet: "Too quiet. Move closer",
  noisy: "Too noisy. Find a quieter room",
};

function LanguagePicker({ value, set }: { value: string; set: (code: string) => void }) {
  return (
    <label className="knob">
      <span className="label">Language spoken</span>
      <select className="field" value={value} onChange={(e) => set(e.target.value)}>
        {spoken.map((l) => (
          <option key={l.code} value={l.code}>
            {l.name}
          </option>
        ))}
      </select>
    </label>
  );
}

function Add({
  clip,
  setClip,
  language,
  setLanguage,
  next,
}: {
  clip?: Clip;
  setClip: (clip?: Clip) => void;
  language: string;
  setLanguage: (code: string) => void;
  next: () => void;
}) {
  const [busy, setBusy] = useState(false);
  const [over, setOver] = useState(false);
  const picker = useRef<HTMLInputElement>(null);
  const passage = PASSAGES[language];

  const keep = async (blob: Blob, name: string) => {
    setBusy(true);
    setProblem("");
    try {
      const { file, seconds } = await toWav(blob, RATE);
      if (seconds && (seconds < 10 || seconds > 60)) {
        setProblem(
          seconds < 10
            ? `That’s only ${Math.floor(seconds)} seconds. Use at least ten.`
            : "That’s longer than a minute. Use a shorter piece, up to 60 seconds.",
        );
        return;
      }
      setClip({ file, seconds, name });
    } catch (error) {
      setProblem(say(error));
    } finally {
      setBusy(false);
    }
  };
  const mic = useRecorder(ENOUGH, (blob) => void keep(blob, "Your recording"));
  const { on, heard, problem, setProblem } = mic;
  const file = (picked?: File) => {
    if (picked && !busy && !on) void keep(picked, picked.name);
  };

  if (on === "recording" || on === "saving")
    return (
      <>
        <h2 className="title">{passage ? "Read this aloud" : "Talk about your day"}</h2>
        <div className="sheet-box rec">
          <BiaStage
            asleep
            mood="listening"
            fill={Math.min(7, Math.floor((heard.talking / ENOUGH) * 7))}
            near={10.8}
            aim={1.25}
          />
          <div className="grid gap-4">
            {passage ? (
              <p className="passage" lang={language}>
                <Words text={passage} at={heard.talking / (ENOUGH + 2)} />
              </p>
            ) : (
              <p className="passage">Say anything you like, in your normal voice.</p>
            )}
            <Level heard={heard}>{VERDICT[heard.verdict]}</Level>
          </div>
        </div>
        <div className="row">
          <button type="button" className="btn dark" disabled={on === "saving"} onClick={mic.stop}>
            <Icon name="stop" />
            Stop
          </button>
          <span className="lead">{clock(heard.seconds)}. Stops by itself when there’s enough.</span>
        </div>
      </>
    );

  return (
    <>
      <div className="grid gap-1">
        <h2 className="title">Add audio</h2>
        <p className="lead">10 to 60 seconds of one person speaking in a quiet room.</p>
      </div>
      {clip ? (
        <div className="sheet-box">
          <div className="flex items-center gap-3">
            <PlayButton id="clip" source={clip.file} name="your audio" />
            <div className="min-w-0 flex-1">
              <span className="clip font-semibold">{clip.name}</span>
              <small className="lead">{clip.seconds ? clock(clip.seconds) : "Ready"}</small>
            </div>
            <Track id="clip" />
            <button
              type="button"
              className="tap"
              aria-label="Remove audio"
              onClick={() => setClip(undefined)}
            >
              <Icon name="close" />
            </button>
          </div>
        </div>
      ) : (
        // biome-ignore lint/a11y/noStaticElementInteractions: dropping is an extra way. The button does the same.
        <div
          className={`drop ${over ? "over" : ""}`}
          onDragOver={(e) => {
            e.preventDefault();
            setOver(true);
          }}
          onDragLeave={() => setOver(false)}
          onDrop={(e) => {
            e.preventDefault();
            setOver(false);
            file(e.dataTransfer.files[0]);
          }}
        >
          <div>
            <h3>{busy ? "Opening your audio…" : "Drop audio here"}</h3>
            <p className="lead">MP3, WAV, M4A, FLAC or OGG</p>
          </div>
          <div className="row justify-center">
            <button
              type="button"
              className="btn main"
              disabled={!!on || busy}
              onClick={() => picker.current?.click()}
            >
              <Icon name="up" />
              Upload file
            </button>
            <button type="button" className="btn ghost" disabled={!!on || busy} onClick={mic.start}>
              <Icon name="clone" />
              {on === "asking" ? "Allow the microphone…" : "Record"}
            </button>
          </div>
        </div>
      )}
      <input
        ref={picker}
        type="file"
        hidden
        accept="audio/*,.m4a,.ogg,.oga,.flac"
        onChange={(e) => {
          const picked = e.target.files?.[0];
          e.target.value = "";
          file(picked);
        }}
      />
      <Trouble>{problem}</Trouble>
      <LanguagePicker value={language} set={setLanguage} />
      <div className="row justify-end">
        <button type="button" className="btn main" disabled={!clip} onClick={next}>
          Continue
        </button>
      </div>
    </>
  );
}

function Details({
  clip,
  language,
  back,
  done,
}: {
  clip: Clip;
  language: string;
  back: () => void;
  done: (voice: Voice) => void;
}) {
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [who, setWho] = useState("");
  const [speaker, setSpeaker] = useState("");
  const [colours, setColours] = useState("tangerine");
  const [agreed, setAgreed] = useState(false);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const client = useQueryClient();
  const { change } = useDesk();
  const other = who === "other_with_permission";
  const ready = !!name.trim() && !!who && agreed && (!other || !!speaker.trim());

  const save = async () => {
    unlock(); // The new voice speaks by itself in a moment.
    setBusy(true);
    setProblem("");
    const form = new FormData();
    const fields = {
      name: name.trim(),
      description: description.trim(),
      language,
      speaker: who,
      speaker_name: (other ? speaker : name).trim(),
      look: colours,
      consent: "true",
    };
    for (const [field, value] of Object.entries(fields)) form.set(field, value);
    form.set("audio", clip.file, "voice.wav");
    try {
      const voice = (await (await send("POST", "/voices/clone", form)).json()) as Voice;
      change({ voice: voice.id });
      done(voice);
      void client.invalidateQueries({ queryKey: ["voices"] });
    } catch (error) {
      setProblem(say(error));
      setBusy(false);
    }
  };

  return (
    <form
      className="grid gap-5"
      onSubmit={(e) => {
        e.preventDefault();
        if (ready) void save();
      }}
    >
      <h2 className="title outline-none" tabIndex={-1}>
        Voice details
      </h2>
      <div className="pair">
        <label className="knob">
          <span className="label">Voice name</span>
          <input
            className="field"
            value={name}
            maxLength={60}
            required
            onChange={(e) => setName(e.target.value)}
          />
        </label>
        <label className="knob">
          <span className="label">Description</span>
          <input
            className="field"
            value={description}
            maxLength={300}
            placeholder="Optional"
            onChange={(e) => setDescription(e.target.value)}
          />
        </label>
      </div>
      <div className="knob">
        <span className="label">Colours</span>
        <Colours value={colours} choose={setColours} />
      </div>
      <div className="knob">
        <span className="label" id="who">
          Who is speaking?
        </span>
        <div className="opts" role="radiogroup" aria-labelledby="who">
          {[
            ["self", "Me"],
            ["other_with_permission", "Someone who gave me permission"],
          ].map(([id, label]) => (
            <label key={id} className="opt">
              <input
                type="radio"
                name="who"
                checked={who === id}
                onChange={() => setWho(id as string)}
              />
              {label}
            </label>
          ))}
        </div>
      </div>
      {other && (
        <label className="knob">
          <span className="label">Speaker’s name</span>
          <input
            className="field"
            value={speaker}
            maxLength={60}
            autoComplete="off"
            onChange={(e) => setSpeaker(e.target.value)}
          />
        </label>
      )}
      <label className="opt">
        <input type="checkbox" checked={agreed} onChange={(e) => setAgreed(e.target.checked)} />
        <span className="font-normal">{STATEMENT}</span>
      </label>
      <Trouble>{problem}</Trouble>
      <div className="row justify-end">
        <button type="button" className="btn ghost" disabled={busy} onClick={back}>
          Back
        </button>
        <button type="submit" className="btn main" disabled={busy || !ready}>
          {busy ? "Creating…" : "Create voice"}
        </button>
      </div>
      <p className="hint">Creating a voice is free. Its first sentence uses about 50 credits.</p>
    </form>
  );
}

function Ready({ voice, again }: { voice: Voice; again: () => void }) {
  const [problem, setProblem] = useState("");
  const [file, setFile] = useState<Blob>();
  const router = useRouter();
  const client = useQueryClient();
  const sound = useSound();
  const id = `hello-${voice.id}`;
  const language = HELLO[voice.language] ? voice.language : "en";
  const line = (HELLO[language] as (name: string) => string)(voice.name);
  const begun = useRef(false);

  const hello = useCallback(async () => {
    setProblem("");
    try {
      const answer = await ask("/api/v1/speech", {
        method: "POST",
        headers: { "Content-Type": "application/json", "Idempotency-Key": id },
        body: JSON.stringify({ voice_id: voice.id, text: line, language }),
      });
      const blob = await answer.blob();
      setFile(blob);
      void client.invalidateQueries({ queryKey: ["me"] });
      void client.invalidateQueries({ queryKey: ["jobs"] });
      await play(id, blob);
    } catch (error) {
      setProblem(say(error));
    }
  }, [voice.id, id, line, language, client]);
  useEffect(() => {
    if (begun.current) return;
    begun.current = true;
    void hello();
  }, [hello]);

  return (
    <>
      <div className="grid gap-1">
        <h2 className="title outline-none" tabIndex={-1}>
          {voice.name} is ready
        </h2>
        <p className="lead">Saved in My voices. Only you can use it.</p>
      </div>
      <div className="sheet-box rec">
        <BiaStage
          look={lookOf(voice)}
          mood={sound.playing && sound.id === id ? "speaking" : file ? "happy" : "thinking"}
          near={10.8}
          aim={1.25}
        />
        <div className="grid gap-4">
          <p className="passage" lang={language}>
            {line}
          </p>
          <div className="flex items-center gap-3">
            {file ? (
              <PlayButton id={id} source={file} name={voice.name} />
            ) : problem ? (
              <button type="button" className="btn ghost" onClick={hello}>
                Try again
              </button>
            ) : (
              <span className="lead">Making the first sentence…</span>
            )}
            {file && <Track id={id} />}
          </div>
        </div>
      </div>
      <Trouble>{problem}</Trouble>
      <div className="row justify-end">
        <button type="button" className="btn ghost" onClick={again}>
          Clone another
        </button>
        <button type="button" className="btn main" onClick={() => router.push("/speak")}>
          Use in Text to speech
        </button>
      </div>
    </>
  );
}
