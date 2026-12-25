"use client";
import { type FormEvent, useState } from "react";
import { ask, say } from "@/lib/api";
import type { Billing } from "@/lib/pay";
import { Trouble } from "./parts";
import { Plans } from "./plans";

const enter = () => location.assign("/welcome"); // A full load, so the server decides again whether to open.

/** The two ways in: a plan, or an access code. */
export function Unlock({ billing, email }: { billing: Billing; email?: string }) {
  if (!billing.open) return <Code />;
  return (
    <>
      <Plans billing={billing} email={email} done={enter} />
      <details className="fold">
        <summary>I have an access code</summary>
        <Code />
      </details>
    </>
  );
}

function Code() {
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    setBusy(true);
    setProblem("");
    try {
      await ask("/api/redeem", {
        method: "POST",
        body: JSON.stringify({ code }),
        headers: { "Content-Type": "application/json" },
      });
      enter();
    } catch (error) {
      setProblem(say(error));
      setBusy(false);
    }
  };

  return (
    <form className="grid gap-[22px]" onSubmit={submit}>
      <label className="knob max-w-[420px]">
        <span className="label">Access code</span>
        <input
          className="field"
          value={code}
          onChange={(e) => setCode(e.target.value)}
          placeholder="VOC-XXXX-XXXX-XXXX"
          autoCapitalize="characters"
          autoCorrect="off"
          autoComplete="off"
          spellCheck={false}
          maxLength={40}
          required
        />
      </label>
      <Trouble>{problem}</Trouble>
      <div className="row">
        <button type="submit" className="btn main" disabled={busy || !code.trim()}>
          {busy ? "Opening…" : "Open my studio"}
        </button>
      </div>
    </form>
  );
}
