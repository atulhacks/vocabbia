"use client";
import { useState } from "react";
import { type Everyday, type Overview, useLook } from "@/lib/admin";
import { say } from "@/lib/api";
import { number } from "@/lib/languages";
import { Trouble } from "../parts";
import { View } from "../studio";
import { Grid, Waiting } from "./parts";

export function Cartesia() {
  const [days, setDays] = useState(30);
  const theirs = useLook<{ on: boolean; left: number; days: Everyday[] }>(`/provider?days=${days}`);
  const ours = useLook<Overview>(`/overview?days=${days}`);
  const counted = new Map<string, number>();
  for (const u of ours.data?.usage ?? []) counted.set(u.day, (counted.get(u.day) ?? 0) + u.credits);
  const rows = (theirs.data?.days ?? [])
    .map((d) => ({ day: d.day, theirs: d.credits, ours: counted.get(d.day) ?? 0 }))
    .filter((d) => d.theirs || d.ours)
    .reverse();
  const sum = (key: "theirs" | "ours") => rows.reduce((n, r) => n + r[key], 0);
  return (
    <View
      title="Cartesia"
      actions={
        <select
          className="field w-auto!"
          aria-label="Period"
          value={days}
          onChange={(e) => setDays(Number(e.target.value))}
        >
          <option value={7}>Last 7 days</option>
          <option value={30}>Last 30 days</option>
          <option value={90}>Last 90 days</option>
        </select>
      }
    >
      <div className="work">
        <div className="col">
          <Trouble>{theirs.error && say(theirs.error)}</Trouble>
          {!theirs.data && !theirs.error && <Waiting />}
          {theirs.data && !theirs.data.on && (
            <section className="sheet-box">
              <h2>Connect Cartesia’s own numbers</h2>
              <p className="lead">
                Then this page shows how many credits we have left, and whether Cartesia counts the
                same as we do.
              </p>
              <ol className="steps">
                <li>
                  In Cartesia, open API keys and make an <b>admin</b> key. It starts with{" "}
                  <code>sk_car_admin_</code> and can’t make speech.
                </li>
                <li>
                  In Render, open <b>vocabbia-api</b>, then Environment.
                </li>
                <li>
                  Add it as <code>CARTESIA_ADMIN_KEY</code> and save. This page fills in by itself.
                </li>
              </ol>
            </section>
          )}
          {theirs.data?.on && (
            <>
              <div className="counts three">
                <div>
                  <span>Left at Cartesia</span>
                  <b>{number(theirs.data.left)}</b>
                  <small>For all customers together</small>
                </div>
                <div>
                  <span>Cartesia counted</span>
                  <b>{number(sum("theirs"))}</b>
                  <small>In {days} days</small>
                </div>
                <div>
                  <span>We counted</span>
                  <b>{number(sum("ours"))}</b>
                  <small>
                    {sum("theirs") === sum("ours")
                      ? "Exactly the same"
                      : `${number(Math.abs(sum("theirs") - sum("ours")))} ${sum("theirs") > sum("ours") ? "fewer" : "more"}`}
                  </small>
                </div>
              </div>
              {rows.length > 0 && (
                <Grid
                  name="Each day"
                  heads={[
                    "Day",
                    { name: "Cartesia", num: true },
                    { name: "Vocabbia", num: true },
                    { name: "Difference", num: true },
                  ]}
                >
                  {rows.map((r) => (
                    <tr key={r.day}>
                      <th scope="row">
                        {new Date(`${r.day}T00:00:00Z`).toLocaleDateString("en-IN", {
                          day: "numeric",
                          month: "short",
                          timeZone: "UTC",
                        })}
                      </th>
                      <td className="num" data-label="Cartesia">
                        {number(r.theirs)}
                      </td>
                      <td className="num" data-label="Vocabbia">
                        {number(r.ours)}
                      </td>
                      <td className="num" data-label="Difference">
                        {number(r.theirs - r.ours)}
                      </td>
                    </tr>
                  ))}
                </Grid>
              )}
              <p className="hint">
                Days are counted in UTC. Voice samples and anything made in Cartesia’s own app cost
                us credits too, but no customer pays for them.
              </p>
            </>
          )}
        </div>
      </div>
    </View>
  );
}
