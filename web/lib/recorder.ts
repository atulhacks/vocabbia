"use client";
import { Problem } from "./api";
import { listenTo, stop as stopSound } from "./sound";

/** What the microphone hears right now. */
export interface Heard {
  seconds: number; // since recording began
  talking: number; // seconds in which someone was talking
  level: number; // 0 to 1
  verdict: "good" | "quiet" | "noisy" | "waiting";
}
export interface Recorder {
  finish(): Promise<Blob>;
  cancel(): void;
}

const quietest = -48; // Below this, in decibels, there is nobody close to the microphone.

/** Asks for the microphone and starts recording. */
export async function record(hear: (heard: Heard) => void): Promise<Recorder> {
  if (!navigator.mediaDevices?.getUserMedia)
    throw new Problem("This browser can’t record. Choose a recording instead.", "microphone");
  stopSound();
  // Safari refuses the microphone while sound is set to playback only, so this has to come first.
  const session = (navigator as { audioSession?: { type: string } }).audioSession;
  if (session) session.type = "play-and-record";
  let stream: MediaStream;
  try {
    // Clean-up that phones do for calls makes a copied voice sound thin, so it is switched off.
    stream = await navigator.mediaDevices.getUserMedia({
      audio: { echoCancellation: false, noiseSuppression: false, autoGainControl: true },
    });
  } catch (error) {
    if (session) session.type = "playback";
    const name = (error as Error).name;
    throw new Problem(
      name === "NotAllowedError"
        ? "The microphone is blocked. Allow it in your browser’s settings for this site, or choose a recording instead."
        : name === "NotFoundError"
          ? "No microphone was found. Connect one, or choose a recording instead."
          : "The microphone could not start. Close other apps that use it and try again.",
      "microphone",
    );
  }
  const context = new AudioContext();
  await context.resume();
  const analyser = context.createAnalyser();
  analyser.fftSize = 2048;
  context.createMediaStreamSource(stream).connect(analyser);
  listenTo(analyser);

  const pieces: Blob[] = [];
  const recorder = new MediaRecorder(stream, { audioBitsPerSecond: 256_000 });
  recorder.ondataavailable = (event) => pieces.push(event.data);
  recorder.start(1000);

  const samples = new Float32Array(analyser.fftSize);
  const recent: number[] = [];
  let talking = 0;
  const began = performance.now();
  let last = began;
  const timer = setInterval(() => {
    analyser.getFloatTimeDomainData(samples);
    let sum = 0;
    for (const s of samples) sum += s * s;
    const loud = 10 * Math.log10(sum / samples.length + 1e-10);
    const now = performance.now();
    recent.push(loud);
    if (recent.length > 60) recent.shift(); // Three seconds.
    const sorted = recent.toSorted((a, b) => a - b);
    const floor = sorted[Math.floor(sorted.length * 0.1)] as number;
    const peak = sorted[Math.floor(sorted.length * 0.9)] as number;
    if (loud > quietest) talking += (now - last) / 1000;
    last = now;
    hear({
      seconds: (now - began) / 1000,
      talking,
      level: Math.min(1, Math.max(0, (loud + 60) / 50)),
      verdict:
        recent.length < 30
          ? "waiting"
          : peak < quietest
            ? "quiet"
            : floor > -36 && peak - floor < 9 // Talking has gaps. Fans and traffic do not.
              ? "noisy"
              : "good",
    });
  }, 50);

  const end = () => {
    clearInterval(timer);
    listenTo(undefined);
    for (const track of stream.getTracks()) track.stop();
    void context.close();
    if (session) session.type = "playback";
  };
  return {
    finish: () =>
      new Promise((resolve) => {
        recorder.onstop = () => {
          end();
          resolve(new Blob(pieces, { type: recorder.mimeType }));
        };
        recorder.stop();
      }),
    cancel: () => {
      recorder.onstop = null;
      if (recorder.state !== "inactive") recorder.stop();
      end();
    },
  };
}

const READY = /\.(wav|mp3|flac|ogg|oga)$/i;

/**
 * Turns any recording the browser can open, such as an iPhone's voice memo, into a WAV that the API
 * accepts. Files it already accepts are sent as they are when the browser can't open them.
 */
export async function toWav(file: Blob, rate: number): Promise<{ file: Blob; seconds: number }> {
  const context = new OfflineAudioContext(1, 1, rate);
  let decoded: AudioBuffer;
  try {
    decoded = await context.decodeAudioData(await file.arrayBuffer()); // Also changes the rate.
  } catch {
    if (file instanceof File && READY.test(file.name)) return { file, seconds: 0 };
    throw new Problem(
      "This file could not be opened. Choose a WAV, MP3, M4A, FLAC or OGG recording.",
      "unsupported_audio",
    );
  }
  const mono = new Float32Array(decoded.length);
  for (let c = 0; c < decoded.numberOfChannels; c++) {
    const channel = decoded.getChannelData(c);
    for (let i = 0; i < mono.length; i++)
      mono[i] = (mono[i] as number) + (channel[i] as number) / decoded.numberOfChannels;
  }
  const bytes = new DataView(new ArrayBuffer(44 + mono.length * 2));
  const word = (at: number, text: string) => {
    for (let i = 0; i < text.length; i++) bytes.setUint8(at + i, text.charCodeAt(i));
  };
  word(0, "RIFF");
  bytes.setUint32(4, 36 + mono.length * 2, true);
  word(8, "WAVEfmt ");
  bytes.setUint32(16, 16, true);
  bytes.setUint16(20, 1, true);
  bytes.setUint16(22, 1, true);
  bytes.setUint32(24, rate, true);
  bytes.setUint32(28, rate * 2, true);
  bytes.setUint16(32, 2, true);
  bytes.setUint16(34, 16, true);
  word(36, "data");
  bytes.setUint32(40, mono.length * 2, true);
  for (let i = 0; i < mono.length; i++)
    bytes.setInt16(44 + i * 2, Math.max(-1, Math.min(1, mono[i] as number)) * 32767, true);
  return { file: new Blob([bytes], { type: "audio/wav" }), seconds: decoded.duration };
}
