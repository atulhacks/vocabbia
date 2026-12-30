"use client";
import { type PointerEvent, useId, useState } from "react";
import { number } from "@/lib/languages";

export interface Day {
  day: string;
  jobs: number;
  credits: number;
}
export const short = (day: string) =>
  new Date(`${day}T00:00:00Z`).toLocaleDateString("en-IN", {
    day: "numeric",
    month: "short",
    timeZone: "UTC",
  });

/** Every day of the period, also the ones without work. The server counts in UTC and leaves those out. */
export function everyDay(span: number, used: Day[]): Day[] {
  const days = new Map<string, Day>();
  for (const u of used) {
    const sum = days.get(u.day);
    days.set(u.day, {
      day: u.day,
      jobs: u.jobs + (sum?.jobs ?? 0),
      credits: u.credits + (sum?.credits ?? 0),
    });
  }
  return Array.from({ length: span }, (_, i) => {
    const day = new Date(Date.now() - (span - 1 - i) * 864e5).toISOString().slice(0, 10);
    return days.get(day) ?? { day, jobs: 0, credits: 0 };
  });
}

/** The next round number above the highest day, so the lines behind the chart mean something. */
const ceiling = (most: number) => {
  const size = 10 ** Math.floor(Math.log10(Math.max(most, 10)));
  return [1, 2, 3, 4, 6, 8, 10].map((n) => n * size).find((n) => n >= most) ?? most;
};

/** A curve through every point that never swings past them. */
function curve(points: [number, number][]) {
  const slope = points.map(([x, y], i) => {
    const [bx, by] = points[i - 1] ?? [x, y];
    const [ax, ay] = points[i + 1] ?? [x, y];
    if ((y - by) * (ay - y) <= 0) return 0;
    return (2 * ((y - by) / (x - bx)) * ((ay - y) / (ax - x))) / ((ay - by) / (x - bx));
  });
  return points.reduce((path, [x, y], i) => {
    const before = points[i - 1];
    if (!before) return `M${x},${y}`;
    const third = (x - before[0]) / 3;
    const from = before[1] + (slope[i - 1] ?? 0) * third;
    return `${path}C${before[0] + third},${from} ${x - third},${y - (slope[i] ?? 0) * third} ${x},${y}`;
  }, "");
}

/** Credits over time. The whole chart is one slider, so arrow keys and a finger read it too. */
export function Area({ days, unit }: { days: Day[]; unit: [string, string] }) {
  const fill = useId();
  const [at, setAt] = useState<number>();
  const top = ceiling(Math.max(...days.map((d) => d.credits)));
  const last = days.length - 1;
  const points = days.map((d, i): [number, number] => [
    (i / last) * 100,
    100 - (d.credits / top) * 100,
  ]);
  const line = curve(points);
  const shown = at === undefined ? undefined : days[at];
  const point = at === undefined ? undefined : points[at];
  const facts = (d: Day) =>
    `${short(d.day)}: ${number(d.credits)} credits, ${number(d.jobs)} ${unit[d.jobs === 1 ? 0 : 1]}`;
  const look = (e: PointerEvent<HTMLInputElement>) => {
    const box = e.currentTarget.getBoundingClientRect();
    setAt(Math.max(0, Math.min(last, Math.round(((e.clientX - box.left) / box.width) * last))));
  };
  const marks = Math.min(7, days.length);
  return (
    <div className="area">
      <div className="scale" aria-hidden="true">
        {[top, top / 2, 0].map((n) => (
          <span key={n}>{new Intl.NumberFormat("en-IN", { notation: "compact" }).format(n)}</span>
        ))}
      </div>
      <div className="plot">
        <svg viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
          <defs>
            <linearGradient id={fill} x1="0" y1="0" x2="0" y2="1">
              <stop offset="0" stopColor="currentColor" stopOpacity="0.32" />
              <stop offset="1" stopColor="currentColor" stopOpacity="0.02" />
            </linearGradient>
          </defs>
          <path d={`${line}L100,100L0,100Z`} fill={`url(#${fill})`} />
          <path
            d={line}
            fill="none"
            stroke="currentColor"
            strokeWidth="1.75"
            vectorEffect="non-scaling-stroke"
          />
        </svg>
        {point && shown && (
          <>
            <i className="hair" style={{ left: `${point[0]}%` }} />
            <i className="spot" style={{ left: `${point[0]}%`, top: `${point[1]}%` }} />
            <div
              className="tip"
              aria-hidden="true"
              style={{
                left: `${point[0]}%`,
                translate: point[0] > 60 ? "calc(-100% - 12px)" : "12px",
              }}
            >
              <b>{short(shown.day)}</b>
              <span>
                Credits <b>{number(shown.credits)}</b>
              </span>
              <span>
                {unit[1][0]?.toUpperCase()}
                {unit[1].slice(1)} <b>{number(shown.jobs)}</b>
              </span>
            </div>
          </>
        )}
        <input
          type="range"
          aria-label="Read one day"
          min={0}
          max={last}
          value={at ?? last}
          aria-valuetext={facts(days[at ?? last] as Day)}
          onChange={(e) => setAt(Number(e.target.value))}
          onFocus={() => setAt((now) => now ?? last)}
          onBlur={() => setAt(undefined)}
          onPointerMove={look}
          onPointerDown={look}
          onPointerLeave={() => setAt(undefined)}
        />
      </div>
      <div className="dates" aria-hidden="true">
        {Array.from({ length: marks }, (_, i) => {
          const d = days[Math.round((i / (marks - 1)) * last)] as Day;
          return <span key={d.day}>{short(d.day)}</span>;
        })}
      </div>
    </div>
  );
}
