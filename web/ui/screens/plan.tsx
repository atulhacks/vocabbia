"use client";
import { useMe } from "@/lib/api";
import { number } from "@/lib/languages";
import { View, WithPlan } from "../studio";

export const day = (date: string) =>
  new Date(date).toLocaleDateString("en-IN", { day: "numeric", month: "long", year: "numeric" });

export const Plan = () => (
  <WithPlan>
    <Current />
  </WithPlan>
);

function Current() {
  const { data: me } = useMe();
  const plan = me?.plan;
  if (!plan) return null;
  return (
    <View title="Plan">
      <div className="work">
        <div className="col thin">
          <div>
            <p className="lead">Current plan</p>
            <h2 className="title">{plan.name}</h2>
          </div>
          <div className="sheet-box">
            <div className="set">
              <div>
                <h3>Credits</h3>
                <p className="lead">
                  {number(me.credits.available)} of {number(plan.monthly_credits)} left
                </p>
              </div>
              <p className="lead">Until {day(plan.period_ends_at)}</p>
            </div>
            <span className="bar" aria-hidden="true">
              <i style={{ width: `${(me.credits.available / plan.monthly_credits) * 100}%` }} />
            </span>
          </div>
          <table>
            <caption className="sr-only">What your plan includes</caption>
            <tbody>
              {[
                ["Credits each month", number(plan.monthly_credits)],
                ["Characters in one script", number(plan.max_characters_per_job)],
                ["Cloned voices", number(plan.max_voices)],
                ["API access", plan.api ? "Included" : "Creator and Studio plans"],
              ].map(([name, value]) => (
                <tr key={name}>
                  <th scope="row">{name}</th>
                  <td className="num">{value}</td>
                </tr>
              ))}
            </tbody>
          </table>
          <p className="hint">
            One credit is one character of speech, or one second of transcription.
          </p>
        </div>
      </div>
    </View>
  );
}
