"use client";
import Link from "next/link";
import { type FormEvent, useState } from "react";
import { ask, Problem, say } from "@/lib/api";
import { number } from "@/lib/languages";
import { type Billing, BLOCKED, type Offer, pay, rupees, settled, talk } from "@/lib/pay";
import { Trouble } from "./parts";

const includes = (p: Offer) =>
  `${number(p.monthly_credits)} credits, about ${talk(p.monthly_credits)} of speech. ${p.max_voices} cloned voices${p.api ? " and API access" : ""}.`;

/** Choosing a plan and paying for it. The same in the studio and before it opens. */
export function Plans({
  billing,
  email,
  done,
}: {
  billing: Billing;
  email?: string;
  done: (now: Billing) => void;
}) {
  const { current } = billing;
  const settledHere = current?.paid && !current.cancelled ? current.plan : undefined;
  const choices = billing.plans.filter((p) => p.id !== settledHere);
  // Someone who already pays gets no suggestion, so a plan is never changed by accident.
  const suggested =
    choices.find((p) => p.id === (current?.plan ?? "creator") && p.room) ??
    choices.find((p) => p.room);
  const [picked, setPicked] = useState(settledHere ? undefined : suggested?.id);
  const [step, setStep] = useState<"" | "opening" | "checking" | "slow">("");
  const [problem, setProblem] = useState("");
  const plan = choices.find((p) => p.id === picked);

  const buy = async (event: FormEvent) => {
    event.preventDefault();
    if (!plan) return;
    setProblem("");
    setStep("opening");
    try {
      const answer = await ask("/api/billing?do=checkout", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ plan: plan.id }),
      });
      const { subscription_id } = (await answer.json()) as { subscription_id: string };
      const paid = await pay({
        key: billing.key_id,
        subscription: subscription_id,
        description: `${plan.name} plan, every month`,
        email,
      });
      if (!paid) {
        setStep("");
        return;
      }
      setStep("checking");
      const now = await settled((b) => b.current?.subscription_id === subscription_id);
      if (now) done(now);
      else setStep("slow");
    } catch (error) {
      setProblem(error instanceof Problem ? say(error) : BLOCKED);
      setStep("");
    }
  };

  if (!choices.length) return null;
  if (step === "checking" || step === "slow")
    return (
      <div className="grid gap-2" role="status">
        <h2>{step === "checking" ? "Confirming your payment…" : "Your payment is on its way"}</h2>
        <p className="lead">
          {step === "checking"
            ? "This usually takes a few seconds. Please keep this page open."
            : "Your bank is taking longer than usual. You don’t need to pay again: your plan opens by itself as soon as the payment arrives. You can close this page."}
        </p>
      </div>
    );

  return (
    <form className="grid gap-5" onSubmit={buy} aria-label="Choose a plan">
      <fieldset className="opts offers">
        <legend className="sr-only">Plan</legend>
        {choices.map((p) => (
          <label key={p.id} className="opt offer">
            <input
              type="radio"
              name="plan"
              value={p.id}
              checked={picked === p.id}
              disabled={!p.room}
              onChange={() => setPicked(p.id)}
            />
            <span className="min-w-0 grow">
              <b>{p.name}</b>
              <small>{p.room ? includes(p) : "Full right now. Please come back soon."}</small>
            </span>
            <span className="price">
              <b>{rupees(p.price)}</b>
              <small>a month</small>
            </span>
          </label>
        ))}
      </fieldset>
      {plan && (
        <p className="hint">
          {rupees(plan.price)} today, then every month until you cancel. Cancel whenever you like
          and keep the rest of the month you paid for.{" "}
          <Link href="/refunds" className="underline">
            Refund rules
          </Link>
          .{current && " Your new plan starts today, and the credits you have left come with you."}
        </p>
      )}
      {plan && billing.test && (
        <p className="hint">
          <b>Test mode: no real money is taken.</b> Pay with card 4718 6091 0820 4366, any future
          date and any CVV, and tick “Save this card”.
        </p>
      )}
      <Trouble>{problem}</Trouble>
      {plan && (
        <div className="row">
          <button type="submit" className="btn main" disabled={step === "opening"}>
            {step === "opening" ? "Opening payment…" : `Pay ${rupees(plan.price)}`}
          </button>
          <span className="hint">UPI or card, by Razorpay</span>
        </div>
      )}
    </form>
  );
}
