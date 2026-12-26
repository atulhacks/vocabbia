"use client";
import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { get, type Page, say, useMe } from "@/lib/api";
import { number } from "@/lib/languages";
import { useFilters } from "../filters";
import { Trouble } from "../parts";
import { View, WithPlan } from "../studio";

interface Day {
  day: string;
  jobs: number;
  credits: number;
}
const short = (day: string) =>
  new Date(`${day}T00:00:00Z`).toLocaleDateString("en-IN", {
    day: "numeric",
    month: "short",
    timeZone: "UTC",
  });

export const Usage = () => (
  <WithPlan>
    <Days />
  </WithPlan>
);

function Days() {
  const { now, set } = useFilters("days", "source");
  const span = [7, 90].find((days) => String(days) === now.days) ?? 30;
  const source = ["web", "telegram", "api"].includes(now.source) ? now.source : "";
  const [at, setAt] = useState<number>();
  const { data: me } = useMe();
  const { data, error } = useQuery({
    queryKey: ["usage", span, source],
    queryFn: () => get<Page<Day>>(`/usage?days=${span}${source && `&source=${source}`}`),
    placeholderData: (before) => before,
  });
  const used = new Map(data?.items.map((d) => [d.day, d]));
  // The server lists only days with work, counted in UTC.
  const days: Day[] = Array.from({ length: span }, (_, i) => {
    const day = new Date(Date.now() - (span - 1 - i) * 864e5).toISOString().slice(0, 10);
    return used.get(day) ?? { day, jobs: 0, credits: 0 };
  });
  const most = Math.max(1, ...days.map((d) => d.credits));
  const sum = (key: "credits" | "jobs") => days.reduce((n, d) => n + d[key], 0);
  const shown = at === undefined ? undefined : days[at];
  const busy = days.filter((d) => d.jobs).reverse();

  return (
    <View
      title="Usage"
      actions={
        <>
          <select
            className="field w-auto!"
            aria-label="Made in"
            value={source}
            onChange={(e) => {
              setAt(undefined);
              set("source", e.target.value);
            }}
          >
            <option value="">Everywhere</option>
            <option value="web">Studio</option>
            <option value="telegram">Telegram</option>
            <option value="api">API</option>
          </select>
          <select
            className="field w-auto!"
            aria-label="Period"
            value={span}
            onChange={(e) => {
              setAt(undefined);
              set("days", e.target.value === "30" ? "" : e.target.value);
            }}
          >
            <option value={7}>Last 7 days</option>
            <option value={30}>Last 30 days</option>
            <option value={90}>Last 90 days</option>
          </select>
        </>
      }
    >
      <div className="work">
        <div className="col">
          {error && <Trouble>{say(error)}</Trouble>}
          <div className="stats">
            <div>
              <span>Credits used</span>
              <b>{number(sum("credits"))}</b>
            </div>
            <div>
              <span>Generations</span>
              <b>{number(sum("jobs"))}</b>
            </div>
            <div>
              <span>Credits left</span>
              <b>{number(me?.credits.available ?? 0)}</b>
            </div>
          </div>
          <section className="sheet-box" aria-label="Credits each day">
            <div className="flex flex-wrap justify-between gap-x-4">
              <h2>Credits each day</h2>
              <p className="chart-tip" role="status">
                {shown
                  ? `${short(shown.day)}: ${number(shown.credits)} credits, ${number(shown.jobs)} generations`
                  : `Highest day: ${number(most === 1 ? 0 : most)}`}
              </p>
            </div>
            {/* biome-ignore lint/a11y/noStaticElementInteractions: only clears what the bars show. */}
            <div className="chart" onMouseLeave={() => setAt(undefined)}>
              {days.map((d, i) => (
                <button
                  key={d.day}
                  type="button"
                  tabIndex={d.jobs ? 0 : -1}
                  aria-label={`${short(d.day)}: ${number(d.credits)} credits`}
                  onMouseEnter={() => setAt(i)}
                  onFocus={() => setAt(i)}
                  onClick={() => setAt(i)}
                >
                  {d.credits > 0 && (
                    <i style={{ height: `max(3px, ${(d.credits / most) * 100}%)` }} />
                  )}
                </button>
              ))}
            </div>
            <div className="chart-ends">
              <span>{short(days[0]?.day ?? "")}</span>
              <span>Today</span>
            </div>
          </section>
          {busy.length > 0 && (
            <table>
              <thead>
                <tr>
                  <th scope="col">Day</th>
                  <th scope="col" className="num">
                    Generations
                  </th>
                  <th scope="col" className="num">
                    Credits
                  </th>
                </tr>
              </thead>
              <tbody>
                {busy.map((d) => (
                  <tr key={d.day}>
                    <td>{short(d.day)}</td>
                    <td className="num">{number(d.jobs)}</td>
                    <td className="num">{number(d.credits)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
          <p className="hint">Days are counted in UTC.</p>
        </div>
      </div>
    </View>
  );
}
