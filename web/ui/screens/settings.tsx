"use client";
import Link from "next/link";
import { useMe } from "@/lib/api";
import { number } from "@/lib/languages";
import { type Account, Photo, Themes, View } from "../studio";
import { day } from "./plan";

const minutes = (seconds: number) => {
  const n = Math.ceil(seconds / 60);
  return n === 1 ? "1 minute" : `${number(n)} minutes`;
};

export function Settings({ account }: { account: Account }) {
  const { data: me } = useMe();
  return (
    <View title="Settings">
      <div className="work">
        <div className="col thin">
          <section className="grid gap-3">
            <h2>Profile</h2>
            <div className="sheet-box">
              <div className="flex items-center gap-4">
                <Photo account={account} />
                <div className="min-w-0">
                  <h3 className="clip">{account.name}</h3>
                  <p className="lead">
                    {account.detail === "Telegram"
                      ? "Your name and photo come from Telegram, and update when you sign in."
                      : account.detail}
                  </p>
                </div>
              </div>
              {me && (
                <dl className="facts">
                  <dt>Member since</dt>
                  <dd>{day(me.since)}</dd>
                  {me.plan && (
                    <>
                      <dt>Plan</dt>
                      <dd>
                        {me.plan.name}, {number(me.credits.available)} credits left.{" "}
                        <Link href="/plan" className="underline">
                          Manage
                        </Link>
                      </dd>
                      <dt>Your voices</dt>
                      <dd>
                        {number(me.totals.voices)} of {number(me.plan.max_voices)}
                      </dd>
                    </>
                  )}
                  <dt>Clips made</dt>
                  <dd>
                    {number(me.totals.clips)}, with {number(me.totals.characters)} characters
                  </dd>
                  <dt>Transcribed</dt>
                  <dd>{minutes(me.totals.transcribed_seconds)}</dd>
                </dl>
              )}
            </div>
          </section>
          <section className="grid gap-3">
            <h2>Appearance</h2>
            <div className="sheet-box">
              <div className="set">
                <p className="lead">System follows your device.</p>
                <Themes theme={account.theme} />
              </div>
            </div>
          </section>
          <section className="grid gap-3">
            <h2>This device</h2>
            <div className="sheet-box">
              <form action="/sign-out" method="post" className="set">
                <p className="lead">
                  Signing out also clears the script you were writing in this browser.
                </p>
                <button type="submit" className="btn ghost">
                  Sign out
                </button>
              </form>
            </div>
          </section>
        </div>
      </div>
    </View>
  );
}
