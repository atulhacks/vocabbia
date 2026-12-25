"use client";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { type FormEvent, useEffect, useRef, useState } from "react";
import { ask, say, useMe } from "@/lib/api";
import { number } from "@/lib/languages";
import { Icon } from "../icons";
import { Empty, Trouble } from "../parts";
import { useDesk, View, WithPlan } from "../studio";
import { day } from "./plan";
import { Webhooks } from "./webhooks";

interface Key {
  id: string;
  name: string;
  hint: string;
  credit_limit: number | null;
  credits_used: number;
  last_used_at: string | null;
  created_at: string;
}

export const Keys = () => (
  <WithPlan>
    <List />
  </WithPlan>
);

function List() {
  const { data: me } = useMe();
  const allowed = !!me?.plan?.api;
  const [making, setMaking] = useState(false);
  const [ending, setEnding] = useState<Key>();
  const { data, error } = useQuery({
    queryKey: ["keys"],
    queryFn: async () =>
      (await (await ask("/api/keys")).json()) as { items: Key[]; address: string },
    enabled: allowed,
  });
  const create = (
    <button type="button" className="btn main" onClick={() => setMaking(true)}>
      Create API key
    </button>
  );
  return (
    <View
      title="Developers"
      actions={
        <>
          <Link href="/docs" className="btn ghost">
            Docs
          </Link>
          {allowed && !!data?.items.length && create}
        </>
      }
    >
      <div className="work">
        <div className="col">
          {!allowed ? (
            <Empty
              title="API keys are part of Creator and Studio"
              action={
                <Link href="/plan" className="btn ghost">
                  See plans
                </Link>
              }
            >
              Use your voices from your own apps and websites.
            </Empty>
          ) : error ? (
            <Trouble>{say(error)}</Trouble>
          ) : (
            data && (
              <>
                {!!data.items.length && <h2>API keys</h2>}
                {data.items.length ? (
                  <div className="rows">
                    {data.items.map((k) => (
                      <div key={k.id} className="line">
                        <span className="grow">
                          <span className="clip">
                            <b>{k.name}</b> <code>{k.hint}</code>
                          </span>
                          <small>
                            Created {day(k.created_at)}.{" "}
                            {k.last_used_at ? `Last used ${day(k.last_used_at)}.` : "Never used."}
                            {k.credits_used > 0 &&
                              ` ${number(k.credits_used)} credits this period.`}
                            {k.credit_limit && ` Limit ${number(k.credit_limit)} credits a month.`}
                          </small>
                        </span>
                        <button type="button" className="btn plain" onClick={() => setEnding(k)}>
                          Revoke
                        </button>
                      </div>
                    ))}
                  </div>
                ) : (
                  <Empty title="No API keys yet" action={create}>
                    A key lets your own app speak with your voices. It spends your credits.
                  </Empty>
                )}
                <Webhooks />
                <section className="grid gap-3 pt-6">
                  <h2>Use it in your app</h2>
                  <p className="lead">Send text and a voice ID. The answer is the audio itself.</p>
                  {/* biome-ignore lint/a11y/noNoninteractiveTabindex: long lines need the keyboard to scroll. */}
                  <pre tabIndex={0}>{`curl ${data.address}/v1/speech \\
  -H "Authorization: Bearer YOUR_KEY" \\
  -H "Content-Type: application/json" \\
  -d '{"voice_id": "VOICE_ID", "text": "Hello!"}' \\
  --output hello.mp3`}</pre>
                  <p className="hint">Find a voice’s ID in Voice library, under its details.</p>
                </section>
              </>
            )
          )}
        </div>
      </div>
      {making && <Create close={() => setMaking(false)} />}
      {ending && <Revoke of={ending} close={() => setEnding(undefined)} />}
    </View>
  );
}

function Create({ close }: { close: () => void }) {
  const box = useRef<HTMLDialogElement>(null);
  const [name, setName] = useState("");
  const [limit, setLimit] = useState("");
  const [voices, setVoices] = useState(false);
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
      const answer = await ask("/api/keys", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          name: name.trim(),
          limit: limit ? Number(limit) : undefined,
          voices,
        }),
      });
      setSecret((await answer.json()).secret);
      void client.invalidateQueries({ queryKey: ["keys"] });
    } catch (error) {
      setProblem(say(error));
      setBusy(false);
    }
  };
  return (
    <dialog ref={box} className="window" aria-labelledby="key-title" onClose={close}>
      {secret ? (
        <div>
          <h2 id="key-title">Save your key now</h2>
          <p className="lead">You won’t be able to see it again. Keep it private.</p>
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
                  () => toast("Key copied."),
                  () => toast("Copying is blocked here. Select the key instead."),
                )
              }
            >
              <Icon name="copy" />
              Copy key
            </button>
          </div>
        </div>
      ) : (
        <form onSubmit={save}>
          <h2 id="key-title">Create API key</h2>
          <label className="knob">
            <span className="label">Name</span>
            <input
              className="field"
              value={name}
              maxLength={60}
              required
              placeholder="My website"
              onChange={(e) => setName(e.target.value)}
            />
          </label>
          <label className="knob">
            <span className="label">Most credits it may use each month</span>
            <input
              className="field"
              type="number"
              inputMode="numeric"
              min={1}
              step={1}
              value={limit}
              placeholder="No limit"
              onChange={(e) => setLimit(e.target.value)}
            />
          </label>
          <label className="opt">
            <input type="checkbox" checked={voices} onChange={(e) => setVoices(e.target.checked)} />
            <span>Let it copy, rename and delete voices</span>
          </label>
          <Trouble>{problem}</Trouble>
          <div className="row justify-end">
            <button type="button" className="btn ghost" onClick={() => box.current?.close()}>
              Cancel
            </button>
            <button type="submit" className="btn main" disabled={busy || !name.trim()}>
              Create key
            </button>
          </div>
        </form>
      )}
    </dialog>
  );
}

function Revoke({ of, close }: { of: Key; close: () => void }) {
  const box = useRef<HTMLDialogElement>(null);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const client = useQueryClient();
  const { toast } = useDesk();
  useEffect(() => box.current?.showModal(), []);
  const end = async () => {
    setBusy(true);
    try {
      await ask(`/api/keys?id=${encodeURIComponent(of.id)}`, { method: "DELETE" });
      await client.invalidateQueries({ queryKey: ["keys"] });
      toast(`${of.name} no longer works.`);
      box.current?.close();
    } catch (error) {
      setProblem(say(error));
      setBusy(false);
    }
  };
  return (
    <dialog ref={box} className="window" aria-labelledby="end-title" onClose={close}>
      <div>
        <h2 id="end-title">Revoke {of.name}?</h2>
        <p className="lead">Anything using this key stops working at once. This can’t be undone.</p>
        <Trouble>{problem}</Trouble>
        <div className="row justify-end">
          <button type="button" className="btn ghost" onClick={() => box.current?.close()}>
            Keep it
          </button>
          <button type="button" className="btn bad" disabled={busy} onClick={end}>
            Revoke key
          </button>
        </div>
      </div>
    </dialog>
  );
}
