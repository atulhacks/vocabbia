"use client";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { type Me, say, useMe } from "@/lib/api";
import { number } from "@/lib/languages";
import { type Billing, BLOCKED, billing, pay, rupees, settled } from "@/lib/pay";
import { Icon } from "../icons";
import { Trouble } from "../parts";
import { Plans } from "../plans";
import { useDesk, View, WithPlan } from "../studio";

export const day = (date: string) =>
  new Date(date).toLocaleDateString("en-IN", { day: "numeric", month: "long", year: "numeric" });

export const Plan = ({ email }: { email?: string }) => (
  <WithPlan>
    <Current email={email} />
  </WithPlan>
);

function Current({ email }: { email?: string }) {
  const { data: me } = useMe();
  const client = useQueryClient();
  const { toast } = useDesk();
  const { data, error } = useQuery({ queryKey: ["billing"], queryFn: () => billing() });
  const plan = me?.plan;
  if (!plan) return null;
  const update = (now: Billing, message: string) => {
    client.setQueryData(["billing"], now);
    void client.invalidateQueries({ queryKey: ["me"] });
    toast(message);
  };
  return (
    <View title="Plan">
      <div className="work">
        <div className="col thin">
          {data?.current?.failing && <Failing billing={data} email={email} update={update} />}
          <div className="sheet-box">
            <div className="set">
              <div>
                <p className="lead">Your plan</p>
                <h2 className="title">{plan.name}</h2>
                <p className="lead">
                  {number(me.credits.available)} left. {number(plan.monthly_credits)} arrive each
                  month.
                </p>
              </div>
            </div>
            <span className="bar" aria-hidden="true">
              <i
                style={{
                  width: `${Math.min(100, (me.credits.available / plan.monthly_credits) * 100)}%`,
                }}
              />
            </span>
            {data?.current && <Next data={data} plan={plan} update={update} />}
          </div>
          <div className="table-box">
            <table>
              <caption className="sr-only">What your plan includes</caption>
              <tbody>
                {[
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
          </div>
          <p className="hint">
            One credit is one character of speech, or one second of transcription.
          </p>
          <Trouble>{error && say(error)}</Trouble>
          {data?.open && !(data.current?.stars && !data.current.cancelled) && (
            <section className="grid gap-3 pt-4">
              <h2>{data.current?.paid ? "Change plan" : "Choose a plan"}</h2>
              <Plans
                key={`${data.current?.plan}${data.current?.cancelled}`}
                billing={data}
                email={email}
                done={(now) => update(now, "Your new plan is ready.")}
              />
            </section>
          )}
          {!!data?.payments.length && <Payments of={data} />}
        </div>
      </div>
    </View>
  );
}

type Update = (now: Billing, message: string) => void;

function Next({
  data: { current, plans },
  plan,
  update,
}: {
  data: Billing;
  plan: NonNullable<Me["plan"]>;
  update: Update;
}) {
  const [asking, setAsking] = useState(false);
  if (!current) return null;
  const price = plans.find((p) => p.id === current.plan)?.price;
  const goesOn = current.paid && !current.cancelled;
  const source = current.paid
    ? "You won’t be charged again."
    : current.stars
      ? "You pay with Stars in Telegram, so change it in the bot, under My plan."
      : "This plan came from an access code.";
  return (
    <div className="set border-line border-t pt-4">
      <div>
        <h3>
          {current.failing
            ? "Payment due"
            : goesOn || (current.stars && !current.cancelled)
              ? "Next payment"
              : "Ends"}
        </h3>
        <p className="lead">
          {goesOn && price
            ? `${rupees(price)} on ${day(current.until)}`
            : `${day(current.until)}. ${source}`}
        </p>
      </div>
      {goesOn && (
        <button type="button" className="btn ghost" onClick={() => setAsking(true)}>
          Cancel plan
        </button>
      )}
      {asking && (
        <Cancel
          name={plan.name}
          until={current.until}
          failing={current.failing}
          close={() => setAsking(false)}
          update={update}
        />
      )}
    </div>
  );
}

function Cancel(o: {
  name: string;
  until: string;
  failing: boolean;
  close: () => void;
  update: Update;
}) {
  const box = useRef<HTMLDialogElement>(null);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  useEffect(() => box.current?.showModal(), []);
  const go = async () => {
    setBusy(true);
    setProblem("");
    try {
      o.update(await billing("cancel"), "Your plan is cancelled. You won’t be charged again.");
      box.current?.close();
    } catch (error) {
      setProblem(say(error));
      setBusy(false);
    }
  };
  return (
    <dialog ref={box} className="window" aria-labelledby="cancel-title" onClose={o.close}>
      <div>
        <h2 id="cancel-title">Cancel the {o.name} plan?</h2>
        <p className="lead">
          {o.failing
            ? "Your last payment did not go through, so the plan ends today."
            : `Everything keeps working until ${day(o.until)}. After that your studio closes, and your voices are kept for when you come back.`}
        </p>
        <Trouble>{problem}</Trouble>
        <div className="row justify-end">
          <button type="button" className="btn ghost" onClick={() => box.current?.close()}>
            Keep my plan
          </button>
          <button type="button" className="btn bad" onClick={go} disabled={busy}>
            {busy ? "Cancelling…" : "Cancel plan"}
          </button>
        </div>
      </div>
    </dialog>
  );
}

function Failing({
  billing: { current, key_id },
  email,
  update,
}: {
  billing: Billing;
  email?: string;
  update: Update;
}) {
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const subscription = current?.subscription_id;
  if (!subscription) return null;
  const fix = async () => {
    setBusy(true);
    setProblem("");
    try {
      const description = "Update how you pay";
      if (await pay({ key: key_id, subscription, description, email, changeCard: true })) {
        const now = await settled((b) => !b.current?.failing);
        if (now) update(now, "Thank you. Your plan goes on.");
        else setProblem("We are still waiting for your bank. You don’t need to do it again.");
      }
    } catch {
      setProblem(BLOCKED);
    }
    setBusy(false);
  };
  return (
    <div className="sheet-box">
      <div className="set">
        <div>
          <h3 className="state bad">
            <Icon name="warn" />
            Your last payment didn’t go through
          </h3>
          <p className="lead">
            Your bank is asked again each day for three days, and everything works until then.
          </p>
        </div>
        <button type="button" className="btn main" onClick={fix} disabled={busy}>
          {busy ? "Opening payment…" : "Update payment"}
        </button>
      </div>
      <Trouble>{problem}</Trouble>
    </div>
  );
}

const Payments = ({ of }: { of: Billing }) => (
  <section className="grid gap-3 pt-4">
    <h2>Payments</h2>
    <div className="table-box">
      <table>
        <thead className="sr-only">
          <tr>
            <th scope="col">Date</th>
            <th scope="col">Amount</th>
            <th scope="col">Receipt</th>
          </tr>
        </thead>
        <tbody>
          {of.payments.map((p) => (
            <tr key={p.id}>
              <th scope="row">
                {day(p.paid_at)}
                {p.test && <small> Test</small>}
              </th>
              <td className="num">
                {rupees(p.amount)}
                {p.refunded > 0 && <small> {rupees(p.refunded)} returned</small>}
              </td>
              <td className="num">
                {p.receipt && (
                  <a href={p.receipt} target="_blank" rel="noreferrer">
                    Receipt<span className="sr-only"> for {day(p.paid_at)}</span>
                  </a>
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  </section>
);
