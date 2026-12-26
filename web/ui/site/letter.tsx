"use client";
import { type FormEvent, useState } from "react";
import { ask, say } from "@/lib/api";
import { Icon } from "../icons";
import { Trouble } from "../parts";

const TOPICS = [
  ["help", "How something works"],
  ["payment", "A payment or a refund"],
  ["privacy", "My personal data, or deleting my account"],
] as const;

/** A letter to the team. About a misused voice, it also asks where the voice is and for the truth. */
export function Letter({ misuse, about = "help" }: { misuse?: boolean; about?: string }) {
  const [state, setState] = useState<"" | "sending" | "sent">("");
  const [problem, setProblem] = useState("");
  const send = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const form = Object.fromEntries(new FormData(event.currentTarget));
    setState("sending");
    setProblem("");
    try {
      await ask("/api/messages", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ ...form, ...(misuse && { topic: "misuse" }) }),
      });
      setState("sent");
    } catch (error) {
      setProblem(say(error));
      setState("");
    }
  };
  if (state === "sent")
    return (
      <div className="note" role="status">
        <p className="state good">
          <Icon name="check" />
          We have your message
        </p>
        <p>
          {misuse
            ? "We look at reports of misused voices before anything else, and we write back to your email address."
            : "We write back to your email address within 48 hours."}
        </p>
      </div>
    );
  return (
    <form className="form" onSubmit={send}>
      {!misuse && (
        <label className="knob">
          <span className="label">What is it about?</span>
          <select className="field" name="topic" defaultValue={about}>
            {TOPICS.map(([value, name]) => (
              <option key={value} value={value}>
                {name}
              </option>
            ))}
          </select>
        </label>
      )}
      <label className="knob">
        <span className="label">Your name</span>
        <input className="field" name="name" autoComplete="name" maxLength={100} required />
      </label>
      <label className="knob">
        <span className="label">Your email address</span>
        <input
          className="field"
          name="email"
          type="email"
          autoComplete="email"
          maxLength={200}
          required
        />
      </label>
      {misuse && (
        <label className="knob">
          <span className="label">Link to the voice or the recording, if you have one</span>
          <input
            className="field"
            name="link"
            maxLength={500}
            placeholder="A Vocabbia voice link, or where you heard it"
          />
        </label>
      )}
      <label className="knob">
        <span className="label">
          {misuse ? "What happened, and whose voice is it?" : "Your message"}
        </span>
        <textarea className="field" name="details" minLength={10} maxLength={4000} required />
      </label>
      {misuse && (
        <label className="opt">
          <input type="checkbox" required />
          <span>What I wrote is true, as far as I know</span>
        </label>
      )}
      <Trouble>{problem}</Trouble>
      <button type="submit" className="btn main justify-self-start" disabled={state === "sending"}>
        {state === "sending" && <Icon name="wait" />}
        {misuse ? "Send report" : "Send message"}
      </button>
    </form>
  );
}
