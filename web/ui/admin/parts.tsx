"use client";
import { useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { type FormEvent, type ReactNode, useEffect, useRef, useState } from "react";
import { type Customer, PAID } from "@/lib/admin";
import { say } from "@/lib/api";
import { Icon } from "../icons";
import { Trouble } from "../parts";
import { useOffice } from "./frame";

type Tone = "good" | "bad" | "warm" | "calm";
/** A word with a dot. The word carries the meaning, and the colour only helps to find it. */
export const Tag = ({ tone = "calm", children }: { tone?: Tone; children: ReactNode }) => (
  <span className={`tag ${tone}`}>{children}</span>
);

/** The one thing worth knowing about a customer first. */
export function State({ of: c }: { of: Customer }) {
  if (c.suspended) return <Tag tone="bad">Suspended</Tag>;
  if (c.failing) return <Tag tone="bad">Payment failing</Tag>;
  if (!c.plan) return <Tag>No plan</Tag>;
  if (c.cancelled) return <Tag tone="warm">Ending</Tag>;
  if (c.provider === "access_code") return <Tag>On a code</Tag>;
  return <Tag tone="good">Paying</Tag>;
}
export const TestMoney = () => <Tag tone="warm">Test money</Tag>;
export const paidWith = (c: Customer) => (c.provider ? PAID[c.provider] : "");

/** Filters live in the address, so a view can be shared, reloaded and returned to. */
export function useFilters<Name extends string>(...names: Name[]) {
  const query = useSearchParams();
  const now = Object.fromEntries(names.map((n) => [n, query.get(n) ?? ""])) as Record<Name, string>;
  const set = (name: Name, value: string) => {
    const next = new URLSearchParams(location.search);
    if (value) next.set(name, value);
    else next.delete(name);
    history.replaceState(null, "", next.size ? `?${next}` : location.pathname);
  };
  const clear = () => history.replaceState(null, "", location.pathname);
  return { now, set, clear, any: names.some((n) => now[n]) };
}

/** A search box that waits until the typing stops. */
export function SearchBox({
  value,
  change,
  label,
}: {
  value: string;
  change(text: string): void;
  label: string;
}) {
  const [text, setText] = useState(value);
  const latest = useRef(change);
  latest.current = change;
  const kept = useRef(value);
  useEffect(() => {
    if (value !== kept.current) setText(value); // Cleared from outside.
    kept.current = value;
  }, [value]);
  useEffect(() => {
    const wait = setTimeout(() => {
      if (text.trim() === kept.current) return;
      kept.current = text.trim();
      latest.current(kept.current);
    }, 250);
    return () => clearTimeout(wait);
  }, [text]);
  return (
    <div className="search">
      <Icon name="search" />
      <input
        className="field"
        type="search"
        aria-label={label}
        placeholder={label}
        value={text}
        onChange={(e) => setText(e.target.value)}
      />
    </div>
  );
}

export function Choice({
  label,
  value,
  change,
  options,
}: {
  label: string;
  value: string;
  change(value: string): void;
  options: (readonly [string, string])[];
}) {
  return (
    <select
      className="field"
      aria-label={label}
      value={value}
      onChange={(e) => change(e.target.value)}
    >
      {options.map(([v, name]) => (
        <option key={v} value={v}>
          {name}
        </option>
      ))}
    </select>
  );
}

/** A table that turns into cards when there is little room. Cells carry their own label for that. */
export const Grid = ({
  name,
  heads,
  children,
}: {
  name: string;
  heads: (string | { name: string; num?: boolean; hidden?: boolean })[];
  children: ReactNode;
}) => (
  // biome-ignore lint/a11y/noNoninteractiveTabindex: a wide table needs the keyboard to scroll.
  <section className="grid-box" aria-label={name} tabIndex={0}>
    <table>
      <thead>
        <tr>
          {heads.map((h) => {
            const head = typeof h === "string" ? { name: h } : h;
            return (
              <th key={head.name} scope="col" className={head.num ? "num" : undefined}>
                {head.hidden ? <span className="sr-only">{head.name}</span> : head.name}
              </th>
            );
          })}
        </tr>
      </thead>
      <tbody>{children}</tbody>
    </table>
  </section>
);

/** Rows that have not arrived yet, already in their place. */
export const Waiting = ({ rows = 8 }: { rows?: number }) => (
  <div className="waiting" role="status" aria-label="Loading">
    {Array.from({ length: rows }, (_, i) => (
      // biome-ignore lint/suspicious/noArrayIndexKey: they are all alike.
      <i key={i} />
    ))}
  </div>
);

export const More = ({
  list,
}: {
  list: { hasNextPage: boolean; isFetchingNextPage: boolean; fetchNextPage(): unknown };
}) =>
  list.hasNextPage && (
    <button
      type="button"
      className="btn ghost justify-self-center"
      disabled={list.isFetchingNextPage}
      onClick={() => list.fetchNextPage()}
    >
      Show more
    </button>
  );

export const Nothing = ({ any, clear, none }: { any: boolean; clear(): void; none: string }) => (
  <div className="empty">
    <h2>{any ? "Nothing matches" : none}</h2>
    {any && (
      <button type="button" className="btn ghost" onClick={clear}>
        Clear filters
      </button>
    )}
  </div>
);

export const CustomerLink = ({ id, name }: { id: string; name: string }) => (
  <Link href={`/admin/customers/${id}`} className="who-link">
    {name}
  </Link>
);

/** Asks before anything is done, and why it is done. The reason goes into the activity log. */
export function Ask({
  title,
  lead,
  button,
  danger,
  ready = true,
  reason: wanted = true,
  children,
  run,
  done,
  close,
}: {
  title: string;
  lead?: ReactNode;
  button: string;
  danger?: boolean;
  ready?: boolean;
  reason?: boolean;
  children?: ReactNode;
  run(reason: string): Promise<unknown>;
  done: string;
  close(): void;
}) {
  const box = useRef<HTMLDialogElement>(null);
  const [reason, setReason] = useState("");
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const client = useQueryClient();
  const { toast } = useOffice();
  useEffect(() => box.current?.showModal(), []);
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    setBusy(true);
    setProblem("");
    try {
      await run(reason.trim());
      await client.invalidateQueries({ queryKey: ["admin"] });
      toast(done);
      box.current?.close();
    } catch (error) {
      setProblem(say(error));
      setBusy(false);
    }
  };
  return (
    <dialog ref={box} className="window" aria-labelledby="ask-title" onClose={close}>
      <form onSubmit={submit}>
        <h2 id="ask-title">{title}</h2>
        {lead && <p className="lead">{lead}</p>}
        {children}
        {wanted && (
          <label className="knob">
            <span className="label">Reason</span>
            <input
              className="field"
              value={reason}
              required
              minLength={3}
              maxLength={300}
              placeholder="Kept in the activity log"
              onChange={(e) => setReason(e.target.value)}
            />
          </label>
        )}
        <Trouble>{problem}</Trouble>
        <div className="row justify-end">
          <button type="button" className="btn ghost" onClick={() => box.current?.close()}>
            Cancel
          </button>
          <button
            type="submit"
            className={danger ? "btn bad" : "btn main"}
            disabled={busy || !ready || (wanted && reason.trim().length < 3)}
          >
            {busy && <Icon name="wait" />}
            {button}
          </button>
        </div>
      </form>
    </dialog>
  );
}
