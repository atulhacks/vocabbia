"use client";
import { useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { type Job, Problem, say, send, useMe } from "@/lib/api";
import { clock, heard as languages, number } from "@/lib/languages";
import { type Heard, type Recorder, record, toWav } from "@/lib/recorder";
import { stop as stopSound } from "@/lib/sound";
import { Icon } from "../icons";
import { PlayButton, Track, Trouble } from "../parts";
import { useDesk, View, WithPlan } from "../studio";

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
  const [timed, setTimed] = useState<string>(); // the job whose words have times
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
    setBusy("Transcribing…");
    const form = new FormData();
    form.set("language", language);
    form.set("audio", recording.file, "recording.wav");
    try {
      const job = (await (await send("POST", "/transcriptions", form)).json()) as Job;
      setText(job.text ?? "");
      setTimed(job.has_captions ? job.id : undefined);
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
    <View title="Speech to text">
      <div className="work">
        <div className="col thin">
          <div className="grid gap-1">
            <h2 className="title">Add a recording</h2>
            <p className="lead">Up to eight minutes. One credit for each second.</p>
          </div>
          {live ? (
            <div className="sheet-box">
              <p className="state good" role="status">
                <Icon name="clone" /> Recording, {clock(live.seconds)}
              </p>
              <button type="button" className="btn dark justify-self-start" onClick={stop}>
                <Icon name="stop" /> Stop
              </button>
            </div>
          ) : recording ? (
            <div className="sheet-box">
              <div className="flex items-center gap-3">
                <PlayButton id="recording" source={recording.file} name="your recording" />
                <div className="min-w-0 flex-1">
                  <span className="clip font-semibold">{recording.name}</span>
                  <small className="lead">{clock(recording.seconds)}</small>
                </div>
                <Track id="recording" />
                <button
                  type="button"
                  className="tap"
                  aria-label="Remove recording"
                  disabled={!!busy}
                  onClick={() => {
                    stopSound();
                    setRecording(undefined);
                    setText(undefined);
                  }}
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
                const file = e.dataTransfer.files[0];
                if (file && !busy) void keep(file, file.name);
              }}
            >
              <div>
                <h3>{busy || "Drop audio here"}</h3>
                <p className="lead">MP3, WAV, M4A, MP4, FLAC or OGG</p>
              </div>
              <div className="row justify-center">
                <button
                  type="button"
                  className="btn main"
                  disabled={!!busy}
                  onClick={() => picker.current?.click()}
                >
                  <Icon name="up" /> Upload file
                </button>
                <button type="button" className="btn ghost" disabled={!!busy} onClick={start}>
                  <Icon name="clone" /> Record
                </button>
              </div>
            </div>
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
          <label className="knob">
            <span className="label">Language spoken</span>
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
          <div className="row justify-end">
            {recording && (
              <span className="lead mr-auto">
                Uses {number(cost)} of your {number(me?.credits.available ?? 0)} credits
              </span>
            )}
            <button
              type="button"
              className="btn main"
              disabled={!recording || !!busy}
              onClick={write}
            >
              {busy || "Transcribe"}
            </button>
          </div>
          <div aria-live="polite">
            {text !== undefined && (
              <div className="sheet-box">
                <div className="flex flex-wrap items-center gap-1">
                  <h2 className="mr-auto">Transcript</h2>
                  {text && (
                    <>
                      <button
                        type="button"
                        className="btn plain"
                        onClick={() =>
                          navigator.clipboard.writeText(text).then(
                            () => toast("Copied."),
                            () => toast("Copying is blocked here. Select the text instead."),
                          )
                        }
                      >
                        <Icon name="copy" /> Copy
                      </button>
                      <button
                        type="button"
                        className="btn plain"
                        onClick={() => {
                          change({ draft: text });
                          router.push("/speak");
                        }}
                      >
                        <Icon name="speak" /> Read aloud
                      </button>
                    </>
                  )}
                </div>
                {text && timed && (
                  <p className="hint">
                    Subtitles for a video:{" "}
                    {["srt", "vtt"].map((kind) => (
                      <a
                        key={kind}
                        href={`/api/v1/jobs/${timed}/captions?format=${kind}`}
                        download={`subtitles.${kind}`}
                        className="mr-3 underline"
                      >
                        Download .{kind}
                      </a>
                    ))}
                  </p>
                )}
                {text ? (
                  <p className="passage" dir="auto" lang={language}>
                    {text}
                  </p>
                ) : (
                  <p className="lead">No words were heard in this recording.</p>
                )}
              </div>
            )}
          </div>
        </div>
      </div>
    </View>
  );
}
