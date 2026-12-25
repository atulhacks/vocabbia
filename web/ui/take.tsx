"use client";
import { useState } from "react";
import { say, send } from "@/lib/api";
import { Trouble } from "./parts";

export function TakeVoice({ code }: { code: string }) {
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const take = async () => {
    setBusy(true);
    setProblem("");
    try {
      await send("POST", `/shared-voices/${encodeURIComponent(code)}`);
      location.assign("/voices");
    } catch (error) {
      setProblem(say(error));
      setBusy(false);
    }
  };
  return (
    <>
      <Trouble>{problem}</Trouble>
      <button type="button" className="btn main justify-self-start" disabled={busy} onClick={take}>
        {busy ? "Adding…" : "Add to my voices"}
      </button>
    </>
  );
}
