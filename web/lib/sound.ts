"use client";
import { useEffect, useSyncExternalStore } from "react";
import { say } from "./api";

/**
 * One place plays sound, so starting anything stops everything else, and Bia moves to whatever is
 * really playing.
 */
interface State {
  id: string | null; // what is loading or playing
  playing: boolean;
  problem: string | null;
}
let state: State = { id: null, playing: false, problem: null };
const listeners = new Set<() => void>();
const set = (next: Partial<State>) => {
  state = { ...state, ...next };
  for (const tell of listeners) tell();
};

let audio: HTMLAudioElement | undefined;
let context: AudioContext | undefined;
let analyser: AnalyserNode | undefined;
let spectrum: Uint8Array<ArrayBuffer> | undefined;
let blobUrl: string | undefined;
let finished: ((whole: boolean) => void) | undefined;
let turn = 0;
let rest: ReturnType<typeof setTimeout> | undefined;

/**
 * Browsers only allow sound that begins with a tap. Speech arrives a moment after the tap, so every
 * button that leads to sound calls this first.
 */
export function unlock() {
  if (typeof window === "undefined") return;
  if (!audio) {
    audio = new Audio();
    audio.preload = "auto";
    const session = (navigator as { audioSession?: { type: string } }).audioSession;
    if (session) session.type = "playback"; // Or an iPhone's silent switch mutes it.
    audio.addEventListener("ended", () => done(true));
    audio.addEventListener("playing", () => set({ playing: true }));
    context = new AudioContext();
    analyser = context.createAnalyser();
    analyser.fftSize = 1024;
    analyser.smoothingTimeConstant = 0.6;
    spectrum = new Uint8Array(analyser.frequencyBinCount);
    context.createMediaElementSource(audio).connect(analyser).connect(context.destination);
  }
  clearTimeout(rest);
  void context?.resume();
  if (audio.paused && !state.id) {
    audio.src = SILENCE;
    audio.play().catch(() => {});
  }
}
const SILENCE =
  "data:audio/wav;base64,UklGRiYAAABXQVZFZm10IBAAAAABAAEARKwAAIhYAQACABAAZGF0YQIAAAAAAA==";

function done(whole: boolean) {
  if (!state.id) return; // The silence that unlocks sound has ended.
  const tell = finished;
  finished = undefined;
  set({ id: null, playing: false });
  clearTimeout(rest);
  // Or the browser keeps showing this tab as playing.
  rest = setTimeout(() => !state.id && void context?.suspend(), 1000);
  tell?.(whole);
}

export function stop() {
  turn++;
  audio?.pause();
  done(false);
}

/** Plays an address or a file. Resolves to true if it was heard to the end. */
export async function play(id: string, source: string | Blob): Promise<boolean> {
  unlock();
  stop();
  const mine = turn;
  const element = audio as HTMLAudioElement;
  if (blobUrl) URL.revokeObjectURL(blobUrl);
  blobUrl = typeof source === "string" ? undefined : URL.createObjectURL(source);
  set({ id, playing: false, problem: null });
  element.src = blobUrl ?? (source as string);
  const heard = new Promise<boolean>((resolve) => {
    finished = resolve;
  });
  try {
    await element.play();
  } catch (error) {
    if (mine !== turn) return heard; // Something else was started meanwhile.
    done(false);
    set({ problem: await reason(element.src, error) });
  }
  return heard;
}

/** An audio element cannot say why it failed, so the address is asked again. */
async function reason(address: string, error: unknown) {
  if ((error as Error).name === "NotAllowedError") return "Tap play to hear it.";
  try {
    const answer = await fetch(address, { headers: { Range: "bytes=0-1" } });
    const said = answer.ok ? null : await answer.json();
    return said?.error?.message ?? "This browser can’t play that sound.";
  } catch (cause) {
    return say(cause);
  }
}

export const toggle = (id: string, source: string | Blob) =>
  state.id === id ? stop() : void play(id, source);

const subscribe = (tell: () => void) => {
  listeners.add(tell);
  return () => void listeners.delete(tell);
};
const quiet: State = { id: null, playing: false, problem: null };
export const useSound = () =>
  useSyncExternalStore(
    subscribe,
    () => state,
    () => quiet,
  );

/** Leaving a screen stops its sound. */
export const useQuietOnLeave = () => useEffect(() => stop, []);

export const position = () => {
  const length = audio?.duration ?? 0;
  return state.playing && audio && Number.isFinite(length) && length > 0
    ? { at: audio.currentTime / length, seconds: audio.currentTime, length }
    : null;
};

/** Seven bands of sound from low to high, each 0 to 1. The recorder can stand in for the player. */
let microphone: AnalyserNode | undefined;
export const listenTo = (source?: AnalyserNode) => {
  microphone = source;
};
const EDGES = [80, 200, 380, 650, 1100, 1900, 3300, 7000];
export function bands(out: Float32Array) {
  const source = microphone ?? (state.playing ? analyser : undefined);
  if (!source) {
    out.fill(0);
    return;
  }
  if (spectrum?.length !== source.frequencyBinCount)
    spectrum = new Uint8Array(source.frequencyBinCount);
  source.getByteFrequencyData(spectrum);
  const width = source.context.sampleRate / source.fftSize;
  for (let band = 0; band < 7; band++) {
    let most = 0;
    const last = Math.ceil((EDGES[band + 1] as number) / width);
    for (let i = Math.floor((EDGES[band] as number) / width); i < last; i++)
      most = Math.max(most, spectrum[i] ?? 0);
    out[band] = Math.max(0, most / 255 - 0.25) / 0.75;
  }
}
