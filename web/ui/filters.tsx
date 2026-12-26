"use client";
import { useSearchParams } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { Icon } from "./icons";

export interface Filters<Name extends string> {
  now: Record<Name, string>;
  set(name: Name, value: string): void;
  change(next: Partial<Record<Name, string>>): void;
  clear(): void;
  any: boolean;
}
const shape = <Name extends string>(
  names: Name[],
  read: (name: Name) => string,
  change: Filters<Name>["change"],
): Filters<Name> => {
  const now = Object.fromEntries(names.map((n) => [n, read(n)])) as Record<Name, string>;
  const empty = Object.fromEntries(names.map((n) => [n, ""])) as Record<Name, string>;
  return {
    now,
    change,
    set: (name, value) => change({ [name]: value } as Partial<Record<Name, string>>),
    clear: () => change(empty),
    any: names.some((n) => now[n]),
  };
};

/** Filters live in the address, so a view can be shared, reloaded and returned to. */
export function useFilters<Name extends string>(...names: Name[]) {
  const query = useSearchParams();
  return shape(
    names,
    (n) => query.get(n) ?? "",
    (changes) => {
      const next = new URLSearchParams(location.search);
      for (const [name, value] of Object.entries<string | undefined>(changes))
        if (value) next.set(name, value);
        else next.delete(name);
      history.replaceState(null, "", next.size ? `?${next}` : location.pathname);
    },
  );
}

/** The same for a window on top of a page, which must leave the address alone. */
export function useOwnFilters<Name extends string>(first: Record<Name, string>) {
  const [now, setNow] = useState(first);
  return shape(
    Object.keys(first) as Name[],
    (n) => now[n],
    (changes) => setNow((before) => ({ ...before, ...changes })),
  );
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
        maxLength={100}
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
