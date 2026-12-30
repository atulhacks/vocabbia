"use client";
import { useQuery } from "@tanstack/react-query";
import { get, type Page, say, useMe } from "@/lib/api";
import { number } from "@/lib/languages";
import { Area, type Day, everyDay, short } from "../area";
import { useFilters } from "../filters";
import { Metric } from "../metric";
import { Trouble } from "../parts";
import { View, WithPlan } from "../studio";

export const Usage = () => (
  <WithPlan>
    <Days />
  </WithPlan>
);

function Days() {
  const { now, set } = useFilters("days", "source");
  const span = [7, 90].find((days) => String(days) === now.days) ?? 30;
  const source = ["web", "telegram", "api"].includes(now.source) ? now.source : "";
  const { data: me } = useMe();
  const { data, error } = useQuery({
    queryKey: ["usage", span, source],
    queryFn: () => get<Page<Day>>(`/usage?days=${span}${source && `&source=${source}`}`),
    placeholderData: (before) => before,
  });
  const days = everyDay(span, data?.items ?? []);
  const sum = (key: "credits" | "jobs") => days.reduce((n, d) => n + d[key], 0);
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
            onChange={(e) => set("source", e.target.value)}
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
            onChange={(e) => set("days", e.target.value === "30" ? "" : e.target.value)}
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
          <div className="metrics three">
            <Metric icon="chart" name="Credits used" value={number(sum("credits"))}>
              In the last {span} days
            </Metric>
            <Metric icon="speak" name="Generations" value={number(sum("jobs"))}>
              Speech and transcripts
            </Metric>
            <Metric
              icon="coins"
              name="Credits left"
              value={number(me?.credits.available ?? 0)}
              to="/plan"
            >
              {me?.plan && `Of ${number(me.plan.monthly_credits)} each month`}
            </Metric>
          </div>
          <section className="sheet-box" aria-label="Credits each day">
            <h2>Credits each day</h2>
            <Area days={days} unit={["generation", "generations"]} />
          </section>
          {busy.length > 0 && (
            <div className="table-box">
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
            </div>
          )}
          <p className="hint">Days are counted in UTC.</p>
        </div>
      </div>
    </View>
  );
}
