"use client";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { type ReactNode, useRef, useState } from "react";
import {
  act,
  type Customer,
  type Dossier,
  PLACE,
  PLANS,
  planName,
  said,
  useLook,
  when,
} from "@/lib/admin";
import { say } from "@/lib/api";
import { languageName, number } from "@/lib/languages";
import { Choice } from "../filters";
import { Icon } from "../icons";
import { Trouble } from "../parts";
import { useOffice } from "./frame";
import { Ask, Grid, paidWith, State, Tag, TestMoney, Waiting } from "./parts";
import { PaymentTable } from "./payments";

type Doing = "erase" | "credits" | "plan" | "end" | "suspend" | "restore" | "tester" | "role";

export function One({ id }: { id: string }) {
  const { data: d, error } = useLook<Dossier>(`/customers/${encodeURIComponent(id)}`);
  const [doing, setDoing] = useState<Doing>();
  const { boss } = useOffice();
  return (
    <div className="view">
      <header className="head">
        <Link href="/admin/customers" className="tap" aria-label="All customers">
          <Icon name="back" />
        </Link>
        <h1 className="clip">{d?.name ?? "Customer"}</h1>
        {d && (
          <span className="tags mr-auto">
            <State of={d} />
            {d.test && <TestMoney />}
            {d.role !== "customer" && <Tag tone="warm">Team</Tag>}
          </span>
        )}
        {d && boss && <Actions of={d} choose={setDoing} />}
      </header>
      {d ? (
        <div className="split">
          <div className="work">
            <div className="col">
              <PlanBox of={d} />
              <Part title="Payments" none="No payments yet." some={d.payments.length}>
                <PaymentTable items={d.payments} />
              </Part>
              <Part title="Own voices" none="No cloned voices." some={d.voices.length}>
                <Voices of={d} />
              </Part>
              <Part
                title="Latest work"
                hint="What they write and record stays private. Only the facts are shown."
                none="Nothing made yet."
                some={d.work.length}
              >
                <Work of={d} />
              </Part>
              <Part title="Credits in and out" none="No credits yet." some={d.credit_moves.length}>
                <Moves of={d} />
              </Part>
            </div>
          </div>
          <aside className="aside">
            <Facts of={d} />
            <section className="grid gap-3">
              <h2>What the team did</h2>
              {d.notes.length ? (
                <ol className="story">
                  {d.notes.map((n) => (
                    <li key={n.id}>
                      <b>{said(n)}</b>
                      {n.details.reason && <span>“{n.details.reason}”</span>}
                      <small>
                        {n.actor}, {when(n.at, true)}
                      </small>
                    </li>
                  ))}
                </ol>
              ) : (
                <p className="hint">Nothing yet.</p>
              )}
            </section>
          </aside>
        </div>
      ) : (
        <div className="work">
          <div className="col">{error ? <Trouble>{say(error)}</Trouble> : <Waiting />}</div>
        </div>
      )}
      {d && doing && <Do what={doing} to={d} close={() => setDoing(undefined)} />}
    </div>
  );
}

function Actions({ of: d, choose }: { of: Dossier; choose(what: Doing): void }) {
  const menu = useRef<HTMLDivElement>(null);
  const { own } = useOffice();
  const item = (what: Doing, name: string, bad = false) => (
    <button
      type="button"
      className={bad ? "bad" : undefined}
      onClick={() => {
        menu.current?.hidePopover();
        choose(what);
      }}
    >
      {name}
    </button>
  );
  return (
    <>
      {d.suspended ? (
        <button type="button" className="btn main" onClick={() => choose("restore")}>
          Open again
        </button>
      ) : d.plan ? (
        <button type="button" className="btn main" onClick={() => choose("credits")}>
          Give credits
        </button>
      ) : (
        <button type="button" className="btn main" onClick={() => choose("plan")}>
          Give a plan
        </button>
      )}
      <button type="button" className="btn ghost" popoverTarget="actions">
        More
        <Icon name="open" />
      </button>
      <div ref={menu} id="actions" popover="auto" className="drop-menu">
        {item(
          "tester",
          d.tester ? "Stop payments with test money" : "Allow payments with test money",
        )}
        {(d.email || d.role !== "customer") && item("role", "Change team role")}
        {d.plan && !(d.cancelled && d.provider !== "access_code") && item("end", "End plan", true)}
        {!d.suspended && d.id !== own && item("suspend", "Suspend", true)}
        {d.role === "customer" && item("erase", "Delete account", true)}
      </div>
    </>
  );
}

function PlanBox({ of: d }: { of: Dossier }) {
  const share = d.monthly_credits ? Math.min(100, (d.credits / d.monthly_credits) * 100) : 0;
  if (!d.plan)
    return (
      <section className="sheet-box">
        <h2>No plan</h2>
        <p className="lead">The studio, the bot and the API stay closed for them.</p>
      </section>
    );
  return (
    <section className="sheet-box" aria-label="Plan">
      <div className="figure">
        <div>
          <span>{paidWith(d)}</span>
          <b>{d.plan_name}</b>
        </div>
        <div>
          <span>Credits left</span>
          <b>{number(d.credits)}</b>
        </div>
        <div>
          <span>{d.cancelled || d.provider === "access_code" ? "Ends" : "Renews"}</span>
          <b>{d.plan_until ? when(d.plan_until) : ""}</b>
        </div>
      </div>
      <span className="bar" aria-hidden="true">
        <i style={{ width: `${share}%` }} />
      </span>
      <p className="hint">
        {number(d.monthly_credits)} credits arrive each month.
        {d.failing && " The last payment failed, and is being tried again for a few days."}
      </p>
    </section>
  );
}

const Part = ({
  title,
  hint,
  none,
  some,
  children,
}: {
  title: string;
  hint?: string;
  none: string;
  some: number;
  children: ReactNode;
}) => (
  <section className="grid gap-2 pt-2">
    <h2>{title}</h2>
    {hint && some > 0 && <p className="hint">{hint}</p>}
    {some > 0 ? children : <p className="hint">{none}</p>}
  </section>
);

function Voices({ of: d }: { of: Dossier }) {
  const { boss } = useOffice();
  const [removing, setRemoving] = useState<Dossier["voices"][number]>();
  return (
    <>
      <Grid
        name="Own voices"
        heads={[
          "Voice",
          "Language",
          "Who agreed",
          { name: "Shared with", num: true },
          "Made",
          { name: "Remove", hidden: true },
        ]}
      >
        {d.voices.map((v) => (
          <tr key={v.id}>
            <th scope="row">{v.name}</th>
            <td data-label="Language">{languageName(v.language)}</td>
            <td data-label="Who agreed">
              {v.agreed_at ? (
                <>
                  {v.speaker_name} <small>{v.speaker === "self" ? "Themselves" : "Gave OK"}</small>
                </>
              ) : (
                <Tag tone="bad">No record</Tag>
              )}
            </td>
            <td className="num" data-label="Shared with">
              {number(v.guests)}
            </td>
            <td data-label="Made">{when(v.created_at)}</td>
            <td className="num">
              {boss && (
                <button
                  type="button"
                  className="btn plain small"
                  aria-label={`Remove ${v.name}`}
                  onClick={() => setRemoving(v)}
                >
                  Remove
                </button>
              )}
            </td>
          </tr>
        ))}
      </Grid>
      {removing && (
        <Ask
          title={`Remove ${removing.name}?`}
          lead={`The voice stops working for ${d.name}${removing.guests ? " and everyone it was shared with" : ""}. It can’t be brought back.`}
          button="Remove voice"
          danger
          run={(reason) =>
            act("POST", `/customers/${d.id}/voices/${removing.id}/remove`, { reason })
          }
          done={`${removing.name} is removed.`}
          close={() => setRemoving(undefined)}
        />
      )}
    </>
  );
}

const KIND: Record<string, string> = {
  speech: "Speech",
  transcription: "Transcript",
  clone: "Clone",
  localize: "Accent",
};
const Work = ({ of: d }: { of: Dossier }) => (
  <Grid
    name="Latest work"
    heads={["What", "Made in", "Result", { name: "Credits", num: true }, "When"]}
  >
    {d.work.map((w) => (
      <tr key={w.id}>
        <th scope="row">{KIND[w.kind] ?? w.kind}</th>
        <td data-label="Made in">{PLACE[w.source]}</td>
        <td data-label="Result">
          {w.status === "succeeded" ? (
            "Done"
          ) : w.status === "failed" ? (
            <Tag tone="bad">Failed{w.error && `: ${w.error.replaceAll("_", " ")}`}</Tag>
          ) : w.status === "cancelled" ? (
            "Cancelled"
          ) : (
            <Tag tone="warm">Working</Tag>
          )}
        </td>
        <td className="num" data-label="Credits">
          {number(w.credits ?? 0)}
        </td>
        <td data-label="When">{when(w.at, true)}</td>
      </tr>
    ))}
  </Grid>
);

const WHY: Record<string, string> = {
  grant: "A new month",
  expiry: "Expired, not used in time",
  adjustment: "Changed by the team",
};
const Moves = ({ of: d }: { of: Dossier }) => (
  <Grid name="Credits in and out" heads={["Why", { name: "Credits", num: true }, "When"]}>
    {d.credit_moves.map((m) => (
      <tr key={m.id}>
        <th scope="row">{WHY[m.reason] ?? m.reason}</th>
        <td className="num" data-label="Credits">
          {m.credits > 0 ? "+" : "−"}
          {number(Math.abs(m.credits))}
        </td>
        <td data-label="When">{when(m.at, true)}</td>
      </tr>
    ))}
  </Grid>
);

function Facts({ of: d }: { of: Dossier }) {
  const { toast } = useOffice();
  const facts: [string, ReactNode][] = [
    ["Email", d.email],
    ["Telegram", d.telegram_id],
    ["Joined", when(d.created_at)],
    ["Spoken", `${number(d.totals.characters)} characters`],
    ["Written", d.totals.transcribed_seconds && `${number(d.totals.transcribed_seconds)} seconds`],
    ["API keys", d.keys && number(d.keys)],
    ["Webhooks", d.webhooks && number(d.webhooks)],
    ["Test money", d.tester && "Allowed"],
  ];
  return (
    <section className="grid gap-3">
      <h2>About</h2>
      <dl className="facts plain">
        {facts.map(
          ([name, value]) =>
            !!value && (
              <div key={name} className="contents">
                <dt>{name}</dt>
                <dd>{value}</dd>
              </div>
            ),
        )}
      </dl>
      <button
        type="button"
        className="btn ghost small justify-self-start"
        onClick={() =>
          navigator.clipboard.writeText(d.id).then(
            () => toast("Customer ID copied."),
            () => toast("Copying is blocked here."),
          )
        }
      >
        <Icon name="copy" />
        Copy customer ID
      </button>
    </section>
  );
}

function Do({ what, to, close }: { what: Doing; to: Customer; close(): void }) {
  const at = `/customers/${to.id}`;
  const [credits, setCredits] = useState("1000");
  const [plan, setPlan] = useState("starter");
  const [days, setDays] = useState("30");
  const [role, setRole] = useState<string>(to.role);
  const [key] = useState(() => crypto.randomUUID());
  const amount = Math.trunc(Number(credits)) || 0;
  switch (what) {
    case "credits":
      return (
        <Ask
          title={`Give ${to.name} credits`}
          lead={`They have ${number(to.credits)} now. Unused credits expire when their month renews.`}
          button={amount < 0 ? `Take ${number(-amount)} credits` : `Give ${number(amount)} credits`}
          danger={amount < 0}
          ready={amount !== 0 && Math.abs(amount) <= 1_000_000}
          run={(reason) => act("POST", `${at}/credits`, { credits: amount, reason, key })}
          done={`${to.name} now has ${number(to.credits + amount)} credits.`}
          close={close}
        >
          <label className="knob">
            <span className="label">Credits</span>
            <input
              className="field"
              type="number"
              inputMode="numeric"
              step={1}
              min={-to.credits}
              max={1_000_000}
              value={credits}
              onChange={(e) => setCredits(e.target.value)}
            />
            <span className="hint">A minus sign takes credits away.</span>
          </label>
        </Ask>
      );
    case "plan":
      return (
        <Ask
          title={`Give ${to.name} a plan`}
          lead="It costs them nothing, and ends by itself."
          button={`Give ${planName(plan)}`}
          ready={Number(days) >= 1 && Number(days) <= 366}
          run={(reason) => act("POST", `${at}/plan`, { plan, days: Number(days), reason })}
          done={`${to.name} has the ${planName(plan)} plan.`}
          close={close}
        >
          <div className="pair">
            {/* biome-ignore lint/a11y/noLabelWithoutControl: Choice draws the select. */}
            <label className="knob">
              <span className="label">Plan</span>
              <Choice label="Plan" value={plan} change={setPlan} options={[...PLANS]} />
            </label>
            <label className="knob">
              <span className="label">Days</span>
              <input
                className="field"
                type="number"
                inputMode="numeric"
                min={1}
                max={366}
                value={days}
                onChange={(e) => setDays(e.target.value)}
              />
            </label>
          </div>
        </Ask>
      );
    case "end":
      return (
        <Ask
          title={`End ${to.name}’s ${to.plan_name} plan?`}
          lead={
            to.provider === "access_code"
              ? "It came from an access code, so it closes at once."
              : `It won’t renew. They keep it until ${to.plan_until ? when(to.plan_until) : "the month ends"}. To close it now, refund the payment.`
          }
          button="End plan"
          danger
          run={(reason) => act("POST", `${at}/plan/end`, { reason })}
          done={`${to.name}’s plan is ending.`}
          close={close}
        />
      );
    case "suspend":
      return (
        <Ask
          title={`Suspend ${to.name}?`}
          lead="The studio, the bot and their API keys stop at once. Nothing is deleted, and you can open it again. A paid plan keeps renewing, so end that too if you need to."
          button="Suspend"
          danger
          run={(reason) => act("PUT", `${at}/suspended`, { on: true, reason })}
          done={`${to.name} is suspended.`}
          close={close}
        />
      );
    case "erase":
      return <Erase to={to} close={close} />;
    case "restore":
      return (
        <Ask
          title={`Open ${to.name}’s workspace again?`}
          lead="Everything works again at once, as it was before."
          button="Open again"
          run={(reason) => act("PUT", `${at}/suspended`, { on: false, reason })}
          done={`${to.name} is back.`}
          close={close}
        />
      );
    case "tester":
      return (
        <Ask
          title={to.tester ? "Stop payments with test money?" : "Allow payments with test money?"}
          lead={
            to.tester
              ? `${to.name} can’t buy plans with test cards any more.`
              : `${to.name} can open plans with a test card, without paying real money.`
          }
          button={to.tester ? "Stop" : "Allow"}
          reason={false}
          run={() => act("PUT", `${at}/tester`, { on: !to.tester })}
          done="Saved."
          close={close}
        />
      );
    case "role":
      return (
        <Ask
          title={`${to.name} on the team`}
          button="Save role"
          reason={false}
          ready={role !== to.role}
          run={() => act("PUT", `${at}/role`, { role })}
          done="Saved. It works from their next click."
          close={close}
        >
          <div className="grid gap-2">
            {(
              [
                ["customer", "Not on the team", "Can’t open this panel"],
                ["support", "Support", "Sees everything here, changes nothing"],
                ["admin", "Admin", "Refunds, credits, plans, suspending and the team"],
              ] as const
            ).map(([value, name, about]) => (
              <label key={value} className="opt">
                <input
                  type="radio"
                  name="role"
                  checked={role === value}
                  onChange={() => setRole(value)}
                />
                <span>
                  {name}
                  <small className="block hint font-normal">{about}</small>
                </span>
              </label>
            ))}
          </div>
        </Ask>
      );
  }
}

/** Nothing brings an account back, so its name has to be typed first. */
function Erase({ to, close }: { to: Customer; close(): void }) {
  const [typed, setTyped] = useState("");
  const router = useRouter();
  return (
    <Ask
      title={`Delete ${to.name}’s account?`}
      lead="Their voices, scripts, recordings and sign-in are deleted for good, and a paid plan stops. Payments stay in our accounts, without a name. Refund first if you owe them money."
      button="Delete account"
      danger
      ready={typed.trim() === to.name.trim()}
      run={async (reason) => {
        await act("POST", `/customers/${to.id}/erase`, { reason });
        router.replace("/admin/customers");
      }}
      done={`${to.name}’s account is deleted.`}
      close={close}
    >
      <label className="knob">
        <span className="label">Type “{to.name}” to confirm</span>
        <input
          className="field"
          value={typed}
          autoComplete="off"
          onChange={(e) => setTyped(e.target.value)}
        />
      </label>
    </Ask>
  );
}
