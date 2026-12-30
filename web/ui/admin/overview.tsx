"use client";
import Link from "next/link";
import { useState } from "react";
import {
  type Customer,
  type Everyday,
  money,
  PAID,
  PLACE,
  planName,
  type Overview as Totals,
  useList,
  useLook,
} from "@/lib/admin";
import { say } from "@/lib/api";
import { number } from "@/lib/languages";
import { Area, everyDay } from "../area";
import { Icon } from "../icons";
import { Metric } from "../metric";
import { Trouble } from "../parts";
import { View } from "../studio";
import { CustomerTable } from "./customers";
import { Waiting } from "./parts";

const LOW = 200_000; // Cartesia credits. About six Creator customers' month.

export function Overview() {
  const [days, setDays] = useState(30);
  const { data: o, error } = useLook<Totals>(`/overview?days=${days}`);
  const newest = useList<Customer>("/customers", { limit: "5" });
  return (
    <View title="Overview">
      <div className="work">
        <div className="col">
          <Trouble>{error && say(error)}</Trouble>
          {o ? (
            <>
              <Attention of={o} />
              <Numbers of={o} />
              <Used usage={o.usage} days={days} change={setDays} />
              <div className="board">
                <Paying of={o} />
                <Where usage={o.usage} days={days} />
                <Room sold={o.credits_sold} all={o.credits_for_sale} />
              </div>
            </>
          ) : (
            !error && <Waiting />
          )}
          {!!newest.data?.pages[0]?.items.length && (
            <section className="grid gap-3">
              <div className="row justify-between">
                <h2>Newest customers</h2>
                <Link href="/admin/customers" className="btn ghost small">
                  See all
                </Link>
              </div>
              <CustomerTable items={newest.data.pages[0].items} />
            </section>
          )}
        </div>
      </div>
    </View>
  );
}

/** What needs someone, first. When nothing does, one quiet line says so. */
function Attention({ of: o }: { of: Totals }) {
  const { data: cartesia, error } = useLook<{ on: boolean; left: number }>("/provider?days=30");
  const todo: [string, string, string?][] = [];
  if (!o.worker)
    todo.push([
      "The worker has stopped",
      "Long scripts, webhooks and renewals are waiting. Check it on Render.",
    ]);
  if (error) todo.push(["Cartesia’s credits can’t be checked", say(error), "/admin/cartesia"]);
  if (cartesia?.on && cartesia.left < LOW)
    todo.push([
      `Only ${number(cartesia.left)} Cartesia credits are left`,
      "When they run out, nobody can make speech. Upgrade the plan or turn on overage.",
      "/admin/cartesia",
    ]);
  if (o.unread)
    todo.push([
      `${o.unread === 1 ? "One message is" : `${number(o.unread)} messages are`} waiting`,
      "We promise an answer within 48 hours, and misuse comes first.",
      "/admin/inbox",
    ]);
  if (o.failing)
    todo.push([
      `${o.failing === 1 ? "One payment is" : `${number(o.failing)} payments are`} failing`,
      "Razorpay tries again for a few days, then the plan closes.",
      "/admin/customers?state=failing",
    ]);
  if (o.stuck_notices)
    todo.push([
      `${number(o.stuck_notices)} payment notices are stuck`,
      "Razorpay told us something and it was not handled. Check the worker’s logs.",
    ]);
  if (o.jobs_today >= 20 && o.failed_today / o.jobs_today > 0.05)
    todo.push([
      `${number(o.failed_today)} of ${number(o.jobs_today)} requests failed today`,
      "Failed work costs customers nothing, but something is wrong.",
    ]);
  if (!todo.length)
    return (
      <p className="calm state good">
        <Icon name="check" />
        Everything is working. Nothing needs you.
      </p>
    );
  return (
    <section className="todo" aria-label="Needs you">
      {todo.map(([title, text, to]) => (
        <div key={title}>
          <Icon name="warn" />
          <p>
            <b>{title}</b> <span>{text}</span>
          </p>
          {to && (
            <Link href={to} className="btn ghost small">
              Look
            </Link>
          )}
        </div>
      ))}
    </section>
  );
}

function Numbers({ of: o }: { of: Totals }) {
  const each = (provider: string) =>
    o.monthly.reduce((sum, m) => sum + (m.provider === provider ? m.amount : 0), 0);
  const stars = each("telegram_stars");
  const took = (recent: boolean) =>
    o.takings.find((t) => t.currency === "INR" && t.recent === recent);
  const now = took(true)?.amount ?? 0;
  const back = took(true)?.refunded ?? 0;
  return (
    <div className="metrics">
      <Metric icon="coins" name="Revenue each month" value={money(each("razorpay"), "INR")}>
        {stars > 0 ? `And ${money(stars, "XTR")} in Telegram` : "From plans that renew"}
        {o.test && ", with test money"}
      </Metric>
      <Metric
        icon="plan"
        name="Came in, last 30 days"
        value={money(now, "INR")}
        move={{ now, before: took(false)?.amount ?? 0 }}
        to="/admin/payments"
      >
        {back ? `${money(back, "INR")} went back in refunds` : "Nothing was refunded"}
      </Metric>
      <Metric
        icon="people"
        name="New customers, 30 days"
        value={number(o.new)}
        move={{ now: o.new, before: o.new_before }}
        to="/admin/customers"
      >
        {number(o.everyone)} in all, {number(o.on_codes)} on a code
      </Metric>
      <Metric icon="speak" name="Requests in 24 hours" value={number(o.jobs_today)}>
        {o.failed_today ? `${number(o.failed_today)} failed` : "None failed"},{" "}
        {o.waiting ? `${number(o.waiting)} in line` : "nobody waits"}
      </Metric>
    </div>
  );
}

function Used({
  usage,
  days,
  change,
}: {
  usage: Everyday[];
  days: number;
  change(days: number): void;
}) {
  const list = everyDay(days, usage);
  return (
    <section className="sheet-box" aria-label="Credits used each day">
      <div className="top">
        <div>
          <h2>Credits used each day</h2>
          <p className="hint">
            {number(list.reduce((n, d) => n + d.credits, 0))} credits in the last {days} days, all
            customers together
          </p>
        </div>
        <select
          className="field w-auto!"
          aria-label="Period"
          value={days}
          onChange={(e) => change(Number(e.target.value))}
        >
          <option value={7}>Last 7 days</option>
          <option value={30}>Last 30 days</option>
          <option value={90}>Last 90 days</option>
        </select>
      </div>
      <Area days={list} unit={["request", "requests"]} />
    </section>
  );
}

function Paying({ of: o }: { of: Totals }) {
  const all = o.monthly.reduce((n, m) => n + m.customers, 0);
  return (
    <section className="sheet-box" aria-label="Who pays for what">
      <div className="top">
        <h2>Paying customers</h2>
        <b className="mid">{number(all)}</b>
      </div>
      {all ? (
        <ul className="meters">
          {o.monthly
            .toSorted((a, b) => b.customers - a.customers)
            .map((m) => (
              <li key={m.provider + m.plan}>
                <span>
                  {planName(m.plan)} <small>{PAID[m.provider]}</small>
                </span>
                <span className="num">{number(m.customers)}</span>
                <i style={{ "--full": `${(m.customers / all) * 100}%` } as React.CSSProperties} />
              </li>
            ))}
        </ul>
      ) : (
        <p className="hint">Nobody pays for a plan yet. Plans from codes are not counted here.</p>
      )}
    </section>
  );
}

function Where({ usage, days }: { usage: Everyday[]; days: number }) {
  const all = usage.reduce((n, u) => n + u.credits, 0) || 1;
  return (
    <section className="sheet-box" aria-label="Where it was made">
      <div className="top">
        <h2>Where it was made</h2>
        <small>{days} days</small>
      </div>
      <ul className="meters">
        {Object.entries(PLACE).map(([source, name]) => {
          const credits = usage.reduce((n, u) => n + (u.source === source ? u.credits : 0), 0);
          const share = (credits / all) * 100;
          return (
            <li key={source}>
              <span>{name}</span>
              <span className="num">
                {number(credits)} <small>{Math.round(share)}%</small>
              </span>
              <i style={{ "--full": `${share}%` } as React.CSSProperties} />
            </li>
          );
        })}
      </ul>
    </section>
  );
}

/** How much of what Cartesia gives us is already promised to customers. */
function Room({ sold, all }: { sold: number; all: number }) {
  const share = all ? Math.min(1, sold / all) : 0;
  return (
    <section className="sheet-box" aria-label="Room to sell">
      <div className="top">
        <h2>Room to sell</h2>
        <b className="mid">{number(Math.max(0, all - sold))}</b>
      </div>
      <i
        className={share > 0.9 ? "ticks full" : "ticks"}
        style={{ "--full": `${share * 100}%` } as React.CSSProperties}
      />
      <p className="hint">
        {number(sold)} of {number(all)} credits a month are promised to customers.{" "}
        {share < 1
          ? "Selling pauses by itself when it is full."
          : "Selling is paused until there is room."}
      </p>
    </section>
  );
}
