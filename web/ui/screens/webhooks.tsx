"use client";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { type FormEvent, useEffect, useRef, useState } from "react";
import { ask, type Page, say } from "@/lib/api";
import { Icon } from "../icons";
import { Trouble } from "../parts";
import { useDesk } from "../studio";
import { day } from "./plan";

interface Hook {
  id: string;
  url: string;
  failing_since?: string;
  stopped_at?: string;
  created_at: string;
}
interface Delivery {
  id: string;
  event: string;
  state: "delivered" | "trying" | "failed";
  tries: number;
  status?: number;
  problem?: string;
  tried_at?: string;
  created_at: string;
}

const LIST = ["webhooks"];
const how = (h: Hook) =>
  h.stopped_at
    ? `Stopped on ${day(h.stopped_at)}. Nothing got through.`
    : h.failing_since
      ? `Not answering since ${day(h.failing_since)}. We keep trying.`
      : `Added ${day(h.created_at)}.`;

export function Webhooks() {
  const [adding, setAdding] = useState(false);
  const [open, setOpen] = useState<string>();
  const [ending, setEnding] = useState<Hook>();
  const { data, error } = useQuery({
    queryKey: LIST,
    queryFn: async () => (await (await ask("/api/webhooks")).json()) as Page<Hook>,
  });
  const shown = data?.items.find((h) => h.id === open);
  return (
    <section className="grid gap-3 pt-6">
      <div className="set">
        <div>
          <h2>Webhooks</h2>
          <p className="lead">
            We call your server when a long script made with a key is ready, so it never has to ask.{" "}
            <Link href="/docs/webhooks" className="underline">
              How webhooks work
            </Link>
          </p>
        </div>
        <button type="button" className="btn ghost" onClick={() => setAdding(true)}>
          Add webhook
        </button>
      </div>
      {error && <Trouble>{say(error)}</Trouble>}
      {!!data?.items.length && (
        <div className="rows">
          {data.items.map((h) => (
            <div key={h.id} className="line">
              <span className="grow">
                <b className="clip">{h.url}</b>
                <small className={h.stopped_at || h.failing_since ? "text-bad!" : undefined}>
                  {how(h)}
                </small>
              </span>
              <button
                type="button"
                className="btn plain"
                aria-label={`Messages to ${h.url}`}
                onClick={() => setOpen(h.id)}
              >
                Messages
              </button>
              <button
                type="button"
                className="btn plain"
                aria-label={`Delete ${h.url}`}
                onClick={() => setEnding(h)}
              >
                Delete
              </button>
            </div>
          ))}
        </div>
      )}
      {adding && <Add close={() => setAdding(false)} />}
      {shown && <Messages of={shown} close={() => setOpen(undefined)} />}
      {ending && <End of={ending} close={() => setEnding(undefined)} />}
    </section>
  );
}

function Add({ close }: { close: () => void }) {
  const box = useRef<HTMLDialogElement>(null);
  const [url, setUrl] = useState("");
  const [secret, setSecret] = useState("");
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const client = useQueryClient();
  const { toast } = useDesk();
  useEffect(() => box.current?.showModal(), []);
  const save = async (event: FormEvent) => {
    event.preventDefault();
    setBusy(true);
    setProblem("");
    try {
      const answer = await ask("/api/webhooks", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ url: url.trim() }),
      });
      setSecret((await answer.json()).secret);
      void client.invalidateQueries({ queryKey: LIST });
    } catch (error) {
      setProblem(say(error));
      setBusy(false);
    }
  };
  return (
    <dialog ref={box} className="window" aria-labelledby="hook-title" onClose={close}>
      {secret ? (
        <div>
          <h2 id="hook-title">Save your signing secret now</h2>
          <p className="lead">
            Your server uses it to check that a message came from us. You won’t be able to see it
            again.
          </p>
          <pre className="whitespace-pre-wrap break-all">{secret}</pre>
          <div className="row justify-end">
            <button type="button" className="btn ghost" onClick={() => box.current?.close()}>
              Done
            </button>
            <button
              type="button"
              className="btn main"
              onClick={() =>
                navigator.clipboard.writeText(secret).then(
                  () => toast("Secret copied."),
                  () => toast("Copying is blocked here. Select the secret instead."),
                )
              }
            >
              <Icon name="copy" />
              Copy secret
            </button>
          </div>
        </div>
      ) : (
        <form onSubmit={save}>
          <h2 id="hook-title">Add webhook</h2>
          <label className="knob">
            <span className="label">Address on your server</span>
            <input
              className="field"
              type="url"
              value={url}
              maxLength={2000}
              required
              placeholder="https://example.com/webhooks/vocabbia"
              onChange={(e) => setUrl(e.target.value)}
            />
          </label>
          <p className="hint">It must start with https:// and be on the public internet.</p>
          <Trouble>{problem}</Trouble>
          <div className="row justify-end">
            <button type="button" className="btn ghost" onClick={() => box.current?.close()}>
              Cancel
            </button>
            <button type="submit" className="btn main" disabled={busy || !url.trim()}>
              Add webhook
            </button>
          </div>
        </form>
      )}
    </dialog>
  );
}

const STATES = { delivered: "Delivered", trying: "Trying again", failed: "Failed" };
const moment = (at: string) =>
  new Date(at).toLocaleString("en-IN", {
    day: "numeric",
    month: "short",
    hour: "numeric",
    minute: "2-digit",
  });

function Messages({ of, close }: { of: Hook; close: () => void }) {
  const box = useRef<HTMLDialogElement>(null);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const client = useQueryClient();
  const at = `/api/webhooks?id=${encodeURIComponent(of.id)}`;
  const { data, error } = useQuery({
    queryKey: [...LIST, of.id],
    queryFn: async () => (await (await ask(at)).json()) as Page<Delivery>,
    refetchInterval: 5_000,
  });
  useEffect(() => box.current?.showModal(), []);
  const go = async (what: "test" | "enable") => {
    setBusy(true);
    setProblem("");
    try {
      await ask(`${at}&do=${what}`, { method: "POST" });
      await client.invalidateQueries({ queryKey: LIST });
    } catch (error) {
      setProblem(say(error));
    }
    setBusy(false);
  };
  return (
    <dialog ref={box} className="window big" aria-labelledby="sent-title" onClose={close}>
      <div className="bar-top">
        <h2 id="sent-title">Messages</h2>
        <button
          type="button"
          className="tap"
          aria-label="Close"
          onClick={() => box.current?.close()}
        >
          <Icon name="close" />
        </button>
      </div>
      <div className="scroll grid gap-4">
        <p className="lead break-all">{of.url}</p>
        <div className="row">
          <button
            type="button"
            className="btn main"
            disabled={busy}
            onClick={() => void go("test")}
          >
            {busy ? "Sending…" : "Send a test"}
          </button>
          {of.stopped_at && (
            <button
              type="button"
              className="btn ghost"
              disabled={busy}
              onClick={() => void go("enable")}
            >
              Start again
            </button>
          )}
        </div>
        <Trouble>{problem || (error && say(error))}</Trouble>
        {data?.items.length ? (
          <table>
            <thead>
              <tr>
                <th scope="col">Message</th>
                <th scope="col">Result</th>
                <th scope="col" className="num">
                  Tries
                </th>
              </tr>
            </thead>
            <tbody>
              {data.items.map((d) => (
                <tr key={d.id}>
                  <td>
                    <code>{d.event}</code>
                    <br />
                    <small className="text-quiet">{moment(d.created_at)}</small>
                  </td>
                  <td>
                    <span className={`state ${d.state === "delivered" ? "good" : "bad"}`}>
                      <Icon name={d.state === "delivered" ? "check" : "warn"} />
                      {STATES[d.state]}
                    </span>
                    {d.problem && <p className="hint">{d.problem}</p>}
                  </td>
                  <td className="num">{d.tries}</td>
                </tr>
              ))}
            </tbody>
          </table>
        ) : (
          data && <p className="hint">Nothing sent yet. Send a test to see it arrive.</p>
        )}
        <p className="hint">The latest 20 messages, kept for 30 days.</p>
      </div>
    </dialog>
  );
}

function End({ of, close }: { of: Hook; close: () => void }) {
  const box = useRef<HTMLDialogElement>(null);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const client = useQueryClient();
  const { toast } = useDesk();
  useEffect(() => box.current?.showModal(), []);
  const end = async () => {
    setBusy(true);
    try {
      await ask(`/api/webhooks?id=${encodeURIComponent(of.id)}`, { method: "DELETE" });
      await client.invalidateQueries({ queryKey: LIST });
      toast("Webhook deleted.");
      box.current?.close();
    } catch (error) {
      setProblem(say(error));
      setBusy(false);
    }
  };
  return (
    <dialog ref={box} className="window" aria-labelledby="unhook-title" onClose={close}>
      <div>
        <h2 id="unhook-title">Delete this webhook?</h2>
        <p className="lead break-all">
          We stop calling {of.url} at once. Its signing secret and messages are deleted too.
        </p>
        <Trouble>{problem}</Trouble>
        <div className="row justify-end">
          <button type="button" className="btn ghost" onClick={() => box.current?.close()}>
            Keep it
          </button>
          <button type="button" className="btn bad" disabled={busy} onClick={end}>
            Delete webhook
          </button>
        </div>
      </div>
    </dialog>
  );
}
