"use client";
import { useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { type Job, Problem, say, send, useMe } from "@/lib/api";
import { clock, heard as languages, number } from "@/lib/languages";
import { type Heard, type Recorder, record, toWav } from "@/lib/recorder";
import { Icon } from "../icons";
import { PlayButton, Trouble } from "../parts";
import { useDesk, WithPlan } from "../studio";

const RATE = 16_000; // Plenty for words, and a small file.
const LONGEST = 8 * 60; // At this rate, eight minutes fit in the 16 MB the API takes.

export const Transcribe = () => (
  <WithPlan>
    <Listen />
  </WithPlan>
);

function Listen() {
  const [recording, setRecording] = useState<{ file: Blob; seconds: number; name: string }>();
  const [language, setLanguage] = useState("en");
  const [live, setLive] = useState<Heard>();
  const [busy, setBusy] = useState("");
  const [problem, setProblem] = useState("");
  const [text, setText] = useState<string>();
  const [over, setOver] = useState(false);
  const mic = useRef<Recorder>(undefined);
  const picker = useRef<HTMLInputElement>(null);
  const { data: me } = useMe();
  const client = useQueryClient();
  const router = useRouter();
  const { change, toast } = useDesk();
  useEffect(() => {
    if (navigator.languages.some((l) => l.startsWith("hi"))) setLanguage("hi");
    return () => mic.current?.cancel();
  }, []);

  const keep = async (blob: Blob, name: string) => {
    setProblem("");
    setText(undefined);
    setBusy("Opening it…");
    try {
      const { file, seconds } = await toWav(blob, RATE);
      if (seconds > LONGEST)
        throw new Problem("That’s longer than eight minutes. Choose a shorter recording.", "long");
      if (seconds === 0)
        throw new Problem("This browser can’t open that file. Try an MP3 or WAV.", "file");
      setRecording({ file, seconds, name });
    } catch (error) {
      setProblem(say(error));
    } finally {
      setBusy("");
    }
  };
  const stop = async () => {
    const now = mic.current;
    mic.current = undefined;
    if (!now) return;
    const blob = await now.finish();
    setLive(undefined);
    await keep(blob, "Your recording");
  };
  const start = async () => {
    setProblem("");
    try {
      mic.current = await record((heard) => {
        setLive(heard);
        if (heard.seconds >= LONGEST - 2) void stop();
      });
    } catch (error) {
      setProblem(say(error));
    }
  };
  const write = async () => {
    if (!recording) return;
    setProblem("");
    setBusy("Listening…");
    const form = new FormData();
    form.set("language", language);
    form.set("audio", recording.file, "recording.wav");
    try {
      const job = (await (await send("POST", "/transcriptions", form)).json()) as Job;
      setText(job.text ?? "");
      void client.invalidateQueries({ queryKey: ["me"] });
      void client.invalidateQueries({ queryKey: ["jobs"] });
    } catch (error) {
      setProblem(say(error));
    } finally {
      setBusy("");
    }
  };

  const cost = recording ? Math.ceil(recording.seconds) : 0;
  return (
    <div className="page">
      <h1>Transcribe</h1>
      <p className="lead">Turn a recording into text, then have any voice read it back.</p>
      <div className="two">
        <div className="box">
          <h2>Your recording</h2>
          {/* biome-ignore lint/a11y/noStaticElementInteractions: dropping is an extra way. The button does the same. */}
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
              const file = e.dataTransfer.files[0];
              if (file && !busy && !live) void keep(file, file.name);
            }}
          >
            {live ? (
              <>
                <p className="state good" role="status">
                  <Icon name="clone" /> Recording, {clock(live.seconds)}
                </p>
                <button type="button" className="btn dark" onClick={stop}>
                  <Icon name="stop" /> Stop
                </button>
              </>
            ) : (
              <>
                {recording && (
                  <div className="row flex-nowrap">
                    <PlayButton
                      small
                      id="recording"
                      source={recording.file}
                      name="your recording"
                    />
                    <span className="min-w-0">
                      <b className="clip">{recording.name}</b> {clock(recording.seconds)}
                    </span>
                  </div>
                )}
                <div className="row">
                  <button
                    type="button"
                    className={`btn small ${recording ? "ghost" : "dark"}`}
                    disabled={!!busy}
                    onClick={() => picker.current?.click()}
                  >
                    {recording ? "Choose another" : "Choose a file"}
                  </button>
                  <button
                    type="button"
                    className="btn ghost small"
                    disabled={!!busy}
                    onClick={start}
                  >
                    Record now
                  </button>
                </div>
                <p className="hint">Up to eight minutes. You can also drop a file here.</p>
              </>
            )}
            <input
              ref={picker}
              type="file"
              hidden
              accept="audio/*,video/mp4,.m4a,.ogg,.oga,.flac"
              onChange={(e) => {
                const file = e.target.files?.[0];
                e.target.value = "";
                if (file) void keep(file, file.name);
              }}
            />
          </div>
          <label className="knob">
            <span className="label">The language being spoken</span>
            <select
              className="field"
              value={language}
              onChange={(e) => setLanguage(e.target.value)}
            >
              {languages.map((l) => (
                <option key={l.code} value={l.code}>
                  {l.name}
                </option>
              ))}
            </select>
          </label>
          <Trouble>{problem}</Trouble>
          <div className="row justify-between">
            <p>
              {recording ? (
                <>
                  Uses <b>{number(cost)}</b> of your {number(me?.credits.available ?? 0)} credits
                </>
              ) : (
                "One credit writes down one second"
              )}
            </p>
            <button
              type="button"
              className="btn main"
              disabled={!recording || !!busy}
              onClick={write}
            >
              {busy || "Write it down"}
            </button>
          </div>
        </div>
        <div className="box">
          <h2>What was said</h2>
          <div aria-live="polite">
            {text === undefined ? (
              <p className="lead">The words appear here.</p>
            ) : text ? (
              <p className="passage" dir="auto" lang={language}>
                {text}
              </p>
            ) : (
              <p className="lead">Bia didn’t hear any words in that one.</p>
            )}
          </div>
          {text && (
            <div className="row">
              <button
                type="button"
                className="btn dark small"
                onClick={() => {
                  change({ draft: text });
                  router.push("/speak");
                }}
              >
                Read it aloud
              </button>
              <button
                type="button"
                className="btn ghost small"
                onClick={() =>
                  navigator.clipboard.writeText(text).then(
                    () => toast("Copied."),
                    () => toast("Copying is blocked here. Select the text instead."),
                  )
                }
              >
                Copy
              </button>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
