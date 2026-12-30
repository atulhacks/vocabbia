"use client";
import { type KeyboardEvent, useEffect, useRef, useState } from "react";
import { Icon, type IconName } from "./icons";

export interface Found {
  id: string;
  icon: IconName;
  name: string;
  detail?: string;
  go(): void;
}
export interface Group {
  name: string;
  finds: Found[];
  filter?: boolean; // Everything is given, and the typing narrows it here.
}

export const screensFor = (
  screens: { path: string; name: string; icon: IconName }[],
  open: (path: string) => void,
): Group => ({
  name: "Go to",
  filter: true,
  finds: screens.map((s) => ({ id: s.path, icon: s.icon, name: s.name, go: () => open(s.path) })),
});

/** ⌘K on a Mac and Ctrl K elsewhere open the search. */
export function useFindKey(open: (on: true) => void) {
  const latest = useRef(open);
  latest.current = open;
  useEffect(() => {
    const press = (e: globalThis.KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && !e.shiftKey && !e.altKey && e.key.toLowerCase() === "k") {
        e.preventDefault();
        latest.current(true);
      }
    };
    addEventListener("keydown", press);
    return () => removeEventListener("keydown", press);
  }, []);
}

export function FindButton({ open }: { open: () => void }) {
  const [key, setKey] = useState("⌘K");
  useEffect(() => {
    if (!/Mac|iPhone|iPad/.test(navigator.userAgent)) setKey("Ctrl K");
  }, []);
  return (
    <button type="button" className="find-open" aria-label="Search" onClick={open}>
      <Icon name="search" />
      <span>Search</span>
      <kbd>{key}</kbd>
    </button>
  );
}

/** One box that searches several things at once, worked with the arrow keys or the mouse. */
export function Finder({
  hint,
  groups,
  late,
  busy,
  close,
}: {
  hint: string;
  groups: Group[];
  late(text: string): void; // What was typed, once the typing stops.
  busy: boolean;
  close(): void;
}) {
  const box = useRef<HTMLDialogElement>(null);
  const [text, setText] = useState("");
  const [at, setAt] = useState(0);
  const tell = useRef(late);
  tell.current = late;
  useEffect(() => box.current?.showModal(), []);
  useEffect(() => {
    const wait = setTimeout(() => tell.current(text.trim()), 200);
    return () => clearTimeout(wait);
  }, [text]);
  const typed = text.trim().toLowerCase();
  const shown = groups
    .map((g) => ({
      ...g,
      finds: g.filter ? g.finds.filter((f) => f.name.toLowerCase().includes(typed)) : g.finds,
    }))
    .filter((g) => g.finds.length);
  const all = shown.flatMap((g) => g.finds);
  const chosen = Math.min(at, all.length - 1);
  const go = (find?: Found) => {
    if (!find) return;
    box.current?.close();
    find.go();
  };
  const keys = (e: KeyboardEvent) => {
    if (e.nativeEvent.isComposing || e.keyCode === 229) return; // Still choosing a letter.
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      const step = e.key === "ArrowDown" ? 1 : -1;
      setAt((chosen + step + all.length) % (all.length || 1));
    } else if (e.key === "Enter") {
      e.preventDefault();
      go(all[chosen]);
    }
  };
  let i = -1;
  return (
    // biome-ignore lint/a11y/useKeyWithClickEvents: Escape closes a dialog by itself.
    <dialog
      ref={box}
      className="window finder"
      aria-label="Search"
      onClose={close}
      onClick={(e) => e.target === box.current && box.current?.close()}
    >
      <div>
        <div className="search">
          <Icon name="search" />
          <input
            className="field"
            role="combobox"
            aria-label="Search"
            aria-expanded="true"
            aria-controls="found"
            aria-activedescendant={all[chosen] ? `found-${chosen}` : undefined}
            placeholder={hint}
            maxLength={100}
            value={text}
            onChange={(e) => {
              setText(e.target.value);
              setAt(0);
            }}
            onKeyDown={keys}
          />
          <button
            type="button"
            className="tap"
            aria-label="Close search"
            onClick={() => box.current?.close()}
          >
            <Icon name="close" />
          </button>
        </div>
        <div id="found" role="listbox" aria-label="Results" className="found">
          {shown.map((g) => (
            // biome-ignore lint/a11y/useSemanticElements: options of a listbox are grouped this way.
            <div key={g.name} role="group" aria-label={g.name}>
              <p aria-hidden="true">{g.name}</p>
              {g.finds.map((f) => {
                i += 1;
                const me = i;
                return (
                  // biome-ignore lint/a11y/useKeyWithClickEvents: the search box handles the keys.
                  // biome-ignore lint/a11y/useFocusableInteractive: focus stays in the search box.
                  <div
                    key={f.id}
                    id={`found-${me}`}
                    role="option"
                    className="find"
                    aria-selected={me === chosen}
                    ref={(el) => {
                      if (me === chosen) el?.scrollIntoView({ block: "nearest" });
                    }}
                    onMouseMove={() => setAt(me)}
                    onClick={() => go(f)}
                  >
                    <Icon name={f.icon} />
                    <span className="clip">{f.name}</span>
                    <small className="clip">{f.detail}</small>
                  </div>
                );
              })}
            </div>
          ))}
        </div>
        {!all.length && !busy && <p className="hint px-3 pb-2">Nothing matches that.</p>}
      </div>
    </dialog>
  );
}
