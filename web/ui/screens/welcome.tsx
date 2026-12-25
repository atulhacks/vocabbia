"use client";
import Link from "next/link";
import { useMe } from "@/lib/api";
import { number } from "@/lib/languages";
import { BiaStage } from "../bia";
import { View } from "../studio";

export function Welcome() {
  const { data: me } = useMe();
  return (
    <View title="Welcome">
      <div className="work">
        <div className="col thin">
          <div className="sheet-box rec">
            <BiaStage mood="happy" near={10.8} aim={1.25} />
            <div className="grid gap-4">
              <div className="grid gap-1">
                <h2 className="title">Your studio is open</h2>
                <p className="lead">
                  {me?.plan
                    ? `You have ${number(me.credits.available)} credits. One credit is one character of speech.`
                    : "Your credits are on their way."}
                </p>
              </div>
              <div className="row">
                <Link href="/clone" className="btn main">
                  Clone my voice
                </Link>
                <Link href="/speak" className="btn ghost">
                  Try a library voice
                </Link>
              </div>
            </div>
          </div>
        </div>
      </div>
    </View>
  );
}
