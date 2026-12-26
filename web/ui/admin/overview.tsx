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
import { Icon } from "../icons";
import { Trouble } from "../parts";
import { View } from "../studio";
import { CustomerTable } from "./customers";
import { TestMoney, Waiting } from "./parts";

const LOW = 200_000; // Cartesia credits. About six Creator customers' month.

export function Overview() {
  const [days, setDays] = useState(30);
  const { data: o, error } = useLook<Totals>(`/overview?days=${days}`);
  const newest = useList<Customer>("/customers", { limit: "5" });
  return (
    <View
      title="Overview"
      actions={
        <select
          className="field w-auto!"
          aria-label="Period of the chart"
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
        <div className="col wide">
          <Trouble>{error && say(error)}</Trouble>
          {o ? (
            <>
              <Attention of={o} />
              <div className="board">
                <Revenue of={o} />
                <Room sold={o.credits_sold} all={o.credits_for_sale} />
              </div>
              <Counts of={o} />
              <div className="board">
                <Used usage={o.usage} days={days} />
                <Where usage={o.usage} days={days} />
              </div>
            </>
          ) : (
            !error && <Waiting />
          )}
          {!!newest.data?.pages[0]?.items.length && (
            <section className="grid gap-2 pt-2">
              <div className="row justify-between">
                <h2>Newest customers</h2>
                <Link href="/admin/customers" className="btn plain small">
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

function Revenue({ of: o }: { of: Totals }) {
  const each = (test: (m: Totals["monthly"][number]) => boolean) =>
    o.monthly.filter(test).reduce((sum, m) => sum + m.amount, 0);
  const rupees = each((m) => m.provider === "razorpay");
  const stars = each((m) => m.provider === "telegram_stars");
  const took = (currency: string, recent: boolean) =>
    o.takings.find((t) => t.currency === currency && t.recent === recent);
  const now = took("INR", true)?.amount ?? 0;
  const before = took("INR", false)?.amount ?? 0;
  const back = took("INR", true)?.refunded ?? 0;
  const most = Math.max(1, ...o.monthly.map((m) => m.customers));
  return (
    <section className="sheet-box big" aria-label="Revenue each month">
      <div className="row justify-between">
        <h2>Revenue each month</h2>
        {o.test && <TestMoney />}
      </div>
      <p className="huge">
        {money(rupees, "INR")}
        {stars > 0 && <small> and {money(stars, "XTR")}</small>}
      </p>
      <div className="figure">
        <div>
          <span>Came in, last 30 days</span>
          <b>{money(now, "INR")}</b>
        </div>
        <div>
          <span>The 30 days before</span>
          <b>{money(before, "INR")}</b>
        </div>
        <div>
          <span>Refunded</span>
          <b>{money(back, "INR")}</b>
        </div>
      </div>
      {o.monthly.length ? (
        <ul className="meters">
          {o.monthly
            .toSorted((a, b) => b.amount - a.amount)
            .map((m) => (
              <li key={m.provider + m.plan}>
                <span>
                  {planName(m.plan)} <small>{PAID[m.provider]}</small>
                </span>
                <i style={{ width: `${(m.customers / most) * 100}%` }} />
                <span className="num">
                  {number(m.customers)} {m.customers === 1 ? "customer" : "customers"}
                </span>
              </li>
            ))}
        </ul>
      ) : (
        <p className="hint">Nobody pays for a plan yet. Plans from codes are not counted here.</p>
      )}
    </section>
  );
}

/** How much of what Cartesia gives us is promised, drawn as Bia: a stack of soft rings. */
function Room({ sold, all }: { sold: number; all: number }) {
  const rings = 11;
  const full = all ? (sold / all) * rings : 0;
  return (
    <section className="sheet-box" aria-label="Room to sell">
      <h2>Room to sell</h2>
      <div className="stack" aria-hidden="true">
        {Array.from({ length: rings }, (_, i) => {
          const from = rings - 1 - i; // The top one is drawn first, and the lowest fills first.
          const share = Math.max(0, Math.min(1, full - from)) * 100;
          const wide = 58 + 42 * Math.sin(((from + 1.5) / (rings + 1)) * Math.PI);
          return (
            <i
              key={from}
              style={{ width: `${wide}%`, "--full": `${share}%` } as React.CSSProperties}
            />
          );
        })}
      </div>
      <p>
        <b className="mid">{number(Math.max(0, all - sold))}</b>
        <span className="hint block">
          credits a month still to sell. {number(sold)} of {number(all)} are promised. Selling
          pauses by itself when it is full.
        </span>
      </p>
    </section>
  );
}

function Counts({ of: o }: { of: Totals }) {
  const more = o.new - o.new_before;
  const counts: [string, string, string, string][] = [
    ["Customers", number(o.everyone), `${number(o.on_codes)} on a code`, "/admin/customers"],
    [
      "New in 30 days",
      number(o.new),
      more === 0
        ? "Same as the 30 before"
        : `${number(Math.abs(more))} ${more > 0 ? "more" : "fewer"} than the 30 before`,
      "/admin/customers",
    ],
    [
      "Requests in 24 hours",
      number(o.jobs_today),
      o.failed_today ? `${number(o.failed_today)} failed` : "None failed",
      "",
    ],
    ["In line right now", number(o.waiting), o.waiting ? "Being made" : "Nobody waits", ""],
  ];
  return (
    <div className="counts">
      {counts.map(([name, value, about, to]) => {
        const inside = (
          <>
            <span>{name}</span>
            <b>{value}</b>
            <small>{about}</small>
          </>
        );
        return to ? (
          <Link key={name} href={to}>
            {inside}
          </Link>
        ) : (
          <div key={name}>{inside}</div>
        );
      })}
    </div>
  );
}

const short = (day: string) =>
  new Date(`${day}T00:00:00Z`).toLocaleDateString("en-IN", {
    day: "numeric",
    month: "short",
    timeZone: "UTC",
  });

function Used({ usage, days }: { usage: Everyday[]; days: number }) {
  const [at, setAt] = useState<number>();
  const list = Array.from({ length: days }, (_, i) => {
    const day = new Date(Date.now() - (days - 1 - i) * 864e5).toISOString().slice(0, 10);
    const on = usage.filter((u) => u.day === day);
    return {
      day,
      credits: on.reduce((n, u) => n + u.credits, 0),
      jobs: on.reduce((n, u) => n + u.jobs, 0),
    };
  });
  const most = Math.max(...list.map((d) => d.credits));
  const shown = at === undefined ? undefined : list[at];
  return (
    <section className="sheet-box" aria-label="Credits used each day">
      <div className="row justify-between">
        <h2>Credits used each day</h2>
        <p className="chart-tip" role="status">
          {shown
            ? `${short(shown.day)}: ${number(shown.credits)} credits, ${number(shown.jobs)} requests`
            : `${number(list.reduce((n, d) => n + d.credits, 0))} in ${days} days`}
        </p>
      </div>
      {/* biome-ignore lint/a11y/noStaticElementInteractions: only clears what the bars show. */}
      <div className="chart" onMouseLeave={() => setAt(undefined)}>
        {list.map((d, i) => (
          <button
            key={d.day}
            type="button"
            tabIndex={d.jobs ? 0 : -1}
            aria-label={`${short(d.day)}: ${number(d.credits)} credits`}
            onMouseEnter={() => setAt(i)}
            onFocus={() => setAt(i)}
            onClick={() => setAt(i)}
          >
            {d.credits > 0 && <i style={{ height: `max(3px, ${(d.credits / most) * 100}%)` }} />}
          </button>
        ))}
      </div>
      <div className="chart-ends">
        <span>{short(list[0]?.day ?? "")}</span>
        <span>Highest day: {number(most)}</span>
        <span>Today</span>
      </div>
    </section>
  );
}

function Where({ usage, days }: { usage: Everyday[]; days: number }) {
  const all = usage.reduce((n, u) => n + u.credits, 0) || 1;
  return (
    <section className="sheet-box content-start" aria-label="Where it was made">
      <h2>Where it was made</h2>
      <ul className="meters tall">
        {Object.entries(PLACE).map(([source, name]) => {
          const credits = usage.reduce((n, u) => n + (u.source === source ? u.credits : 0), 0);
          return (
            <li key={source}>
              <span>{name}</span>
              <span className="num">
                {number(credits)} <small>{Math.round((credits / all) * 100)}%</small>
              </span>
              <i style={{ width: `${(credits / all) * 100}%` }} />
            </li>
          );
        })}
      </ul>
      <p className="hint">Credits in the last {days} days. Days are counted in UTC.</p>
    </section>
  );
}
