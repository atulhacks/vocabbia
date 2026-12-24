"use client";
import { useMe } from "@/lib/api";
import { number } from "@/lib/languages";
import { Tower } from "../parts";
import { WithPlan } from "../studio";

export function Plan({ email }: { email: string }) {
  const { data: me } = useMe();
  const plan = me?.plan;
  return (
    <>
      <WithPlan>
        {me && plan && (
          <div className="page">
            <h1>Plan</h1>
            <div className="plan-box">
              <Tower all={plan.monthly_credits} left={me.credits.available} />
              <div>
                <p>
                  You’re on <b>{plan.name}</b>
                </p>
                <p className="big">{number(me.credits.available)}</p>
                <p>
                  credits left of {number(plan.monthly_credits)}, until{" "}
                  {new Date(plan.period_ends_at).toLocaleDateString("en-IN", {
                    day: "numeric",
                    month: "long",
                  })}
                  .
                </p>
              </div>
            </div>
            <p className="lead">
              One credit says one letter, or writes down one second. You can keep {plan.max_voices}{" "}
              voices of your own, and speak up to {number(plan.max_characters_per_job)} letters at a
              time.
            </p>
          </div>
        )}
      </WithPlan>
      <form action="/sign-out" method="post" className="page pt-0!">
        <div className="row border-line border-t-2 pt-6">
          <p className="mr-auto">Signed in as {email}</p>
          <button type="submit" className="btn ghost small">
            Sign out
          </button>
        </div>
      </form>
    </>
  );
}
