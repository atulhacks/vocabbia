"use client";
import { useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { type FormEvent, useState } from "react";
import { ask, say } from "@/lib/api";
import { BiaStage } from "./bia";
import { Trouble } from "./parts";

/** Turns an access code into a plan. */
export function Unlock() {
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const router = useRouter();
  const client = useQueryClient();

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
      router.push("/welcome");
      await client.invalidateQueries({ queryKey: ["me"] });
    } catch (error) {
      setProblem(say(error));
      setBusy(false);
    }
  };

  return (
    <div className="clone">
      <div className="booth">
        <BiaStage mood={problem ? "oops" : "idle"} near={10.4} aim={1.25} />
        <p className="says">Hello! I’m Bia. I turn words into voice.</p>
      </div>
      <form className="clone-steps" onSubmit={submit}>
        <h1>Enter your access code</h1>
        <p className="lead">
          A code opens the studio and fills it with credits. Plans you can buy here are coming soon.
        </p>
        <label className="knob max-w-[420px]">
          <span className="label">Access code</span>
          <input
            className="field"
            value={code}
            onChange={(e) => setCode(e.target.value)}
            placeholder="VOC-XXXX-XXXX-XXXX"
            autoCapitalize="characters"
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
    </div>
  );
}
