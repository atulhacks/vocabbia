"use client";
import { type ReactNode, useEffect, useMemo, useRef, useState } from "react";
import { clock, number } from "@/lib/languages";
import { type Look, look } from "@/lib/looks";
import { position, toggle, useSound } from "@/lib/sound";
import { Portrait } from "./bia";
import { Icon } from "./icons";

export function PlayButton({
  id,
  source,
  name,
  small,
}: {
  id: string;
  source: string | Blob;
  name: string;
  small?: boolean;
}) {
  const sound = useSound();
  const on = sound.id === id;
  return (
    <button
      type="button"
      className={small ? "round sm" : "round"}
      aria-label={on ? `Stop ${name}` : `Play ${name}`}
      onClick={() => toggle(id, source)}
    >
      <Icon name={on ? (sound.playing ? "stop" : "wait") : "play"} />
    </button>
  );
}

/** Runs on every frame while this sound plays, without drawing the page again. */
function useFrames(playing: boolean, draw: (now: ReturnType<typeof position>) => void) {
  const latest = useRef(draw);
  latest.current = draw;
  useEffect(() => {
    if (!playing) return;
    let frame = 0;
    const tick = () => {
      latest.current(position());
      frame = requestAnimationFrame(tick);
    };
    tick();
    return () => {
      cancelAnimationFrame(frame);
      latest.current(null);
    };
  }, [playing]);
}

export function Track({ id }: { id: string }) {
  const sound = useSound();
  const bar = useRef<HTMLElement>(null);
  const time = useRef<HTMLTimeElement>(null);
  useFrames(sound.playing && sound.id === id, (now) => {
    if (bar.current) bar.current.style.transform = `scaleX(${now?.at ?? 0})`;
    if (time.current)
      time.current.textContent = now ? `${clock(now.seconds)} of ${clock(now.length)}` : "";
  });
  return (
    <>
      <span className="track" aria-hidden="true">
        <i ref={bar} />
      </span>
      <time ref={time} className="time" />
    </>
  );
}

const rest = (word: string) => (/[.!?।…؟。！？]$/.test(word) ? 7 : /[,;:،、]$/.test(word) ? 3 : 1);

/**
 * Text whose words light up while it is spoken. Where each word falls is worked out from its length
 * and the pauses around it, so it is close, not exact.
 */
export function Words({
  text,
  at,
  playing,
}: {
  text: string;
  at?: number; // 0 to 1, when something other than the player sets the pace
  playing?: boolean;
}) {
  const words = useMemo(() => {
    const pieces = text.split(/(\s+)/);
    let sum = 0;
    const timed = pieces.map((piece) => {
      if (/^\s*$/.test(piece)) return { piece, end: sum, word: false };
      sum += [...piece].length + rest(piece);
      return { piece, end: sum, word: true };
    });
    return timed.map((w) => ({ ...w, end: w.end / (sum || 1) }));
  }, [text]);
  const [now, setNow] = useState(-1);
  const current = useRef<HTMLSpanElement>(null);
  const find = (part: number) => words.findIndex((w) => w.word && w.end >= part);
  useFrames(!!playing, (p) => setNow(p ? find(p.at) : -1));
  const index = at === undefined ? now : at >= 1 ? words.length : at > 0 ? find(at) : -1;
  // biome-ignore lint/correctness/useExhaustiveDependencies: scrolls when the word changes.
  useEffect(() => {
    if (playing) current.current?.scrollIntoView({ block: "nearest" });
  }, [index, playing]);
  return words.map((w, i) =>
    w.word ? (
      <span
        // biome-ignore lint/suspicious/noArrayIndexKey: words never change places.
        key={i}
        ref={i === index ? current : undefined}
        className={`word ${i < index ? "past" : i === index ? "now" : ""}`}
      >
        {w.piece}
      </span>
    ) : (
      w.piece
    ),
  );
}

export const Trouble = ({ children }: { children: ReactNode }) => (
  <p role="alert" className="state bad">
    {children && <Icon name="warn" />}
    {children}
  </p>
);

export function Empty({
  title,
  children,
  action,
  face = look("tangerine"),
}: {
  title: string;
  children: ReactNode;
  action?: ReactNode;
  face?: Look;
}) {
  return (
    <div className="empty">
      <Portrait look={face} className="face" />
      <h2>{title}</h2>
      <p>{children}</p>
      {action}
    </div>
  );
}

const RING = 20_000;
/** Credits as a tower of rings. Used rings fade. */
export function Tower({ all, left }: { all: number; left: number }) {
  const rings = Math.ceil(all / RING);
  return (
    <div className="tower" role="img" aria-label={`${number(left)} of ${number(all)} credits left`}>
      {Array.from({ length: rings }, (_, k) => {
        const i = rings - 1 - k;
        return (
          <i
            key={i}
            className={i * RING >= left ? "used" : ""}
            style={{
              width: 180 * (0.86 + 0.14 * Math.cos(i * 0.75)),
              background: i % 2 ? "#FFF1E8" : "#FF7A1A",
            }}
          />
        );
      })}
    </div>
  );
}
