"use client";
import Link from "next/link";
import { useMe } from "@/lib/api";
import { number } from "@/lib/languages";
import { BiaStage } from "../bia";

export function Welcome() {
  const { data: me } = useMe();
  return (
    <div className="clone">
      <div className="booth">
        <BiaStage mood="happy" near={10.4} aim={1.25} />
        <p className="says">Yay! What shall we do first?</p>
      </div>
      <div className="clone-steps">
        <h1>You’re in!</h1>
        <p className="lead">
          {me?.plan
            ? `You have ${number(me.credits.available)} credits. One credit says one letter.`
            : "Your credits are on their way."}
        </p>
        <div className="row">
          <Link href="/clone" className="btn main">
            Copy my voice
          </Link>
          <Link href="/speak" className="btn ghost">
            Try a ready-made voice
          </Link>
        </div>
      </div>
    </div>
  );
}
