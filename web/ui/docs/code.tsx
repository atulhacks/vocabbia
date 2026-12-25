"use client";
import { useState, useSyncExternalStore } from "react";
import { Icon } from "../icons";

const KEPT = "vocabbia:code";
const NAMES = { curl: "cURL", js: "JavaScript", python: "Python" } as const;
type Language = keyof typeof NAMES;

// Choosing a language once changes every example, on every page.
const watching = new Set<() => void>();
let chosen: Language | undefined;
const watch = (tell: () => void) => {
  watching.add(tell);
  return () => watching.delete(tell);
};
function current(): Language {
  if (!chosen) {
    chosen = "curl";
    try {
      const kept = localStorage.getItem(KEPT);
      if (kept && kept in NAMES) chosen = kept as Language;
    } catch {} // Storage can be switched off.
  }
  return chosen;
}
function choose(next: Language) {
  chosen = next;
  try {
    localStorage.setItem(KEPT, next);
  } catch {}
  for (const tell of watching) tell();
}

/** One example, in each language someone may use. */
export function Code({ samples, label }: { samples: Record<Language, string>; label: string }) {
  const now = useSyncExternalStore(watch, current, () => "curl" as const);
  return (
    <div className="sample">
      {/* biome-ignore lint/a11y/useSemanticElements: these are buttons, not form fields. */}
      <div className="bar-top" role="group" aria-label={`${label}: language`}>
        {(Object.keys(NAMES) as Language[]).map((l) => (
          <button key={l} type="button" aria-pressed={now === l} onClick={() => choose(l)}>
            {NAMES[l]}
          </button>
        ))}
        <Copy text={samples[now]} what={label} />
      </div>
      {/* biome-ignore lint/a11y/noNoninteractiveTabindex: long lines need the keyboard to scroll. */}
      <pre tabIndex={0}>{samples[now]}</pre>
    </div>
  );
}

export const Block = ({ name, children }: { name: string; children: string }) => (
  <div className="sample">
    <div className="bar-top">
      <span>{name}</span>
      <Copy text={children} what={name} />
    </div>
    {/* biome-ignore lint/a11y/noNoninteractiveTabindex: long lines need the keyboard to scroll. */}
    <pre tabIndex={0}>{children}</pre>
  </div>
);

function Copy({ text, what }: { text: string; what: string }) {
  const [done, setDone] = useState(false);
  return (
    <button
      type="button"
      className="tap"
      aria-label={done ? "Copied" : `Copy: ${what}`}
      onClick={() =>
        navigator.clipboard.writeText(text).then(
          () => {
            setDone(true);
            setTimeout(() => setDone(false), 2_000);
          },
          () => {}, // Blocked. The text can still be selected.
        )
      }
    >
      <Icon name={done ? "check" : "copy"} />
    </button>
  );
}
