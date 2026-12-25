"use client";
import { QueryClientProvider } from "@tanstack/react-query";
import Link from "next/link";
import { usePathname } from "next/navigation";
import {
  createContext,
  type ReactNode,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { makeClient, useMe } from "@/lib/api";
import { number } from "@/lib/languages";
import { stop, useSound } from "@/lib/sound";
import { Icon, type IconName } from "./icons";

/** What someone was doing. Kept in this browser, so nothing typed is lost. */
interface Work {
  draft: string;
  voice?: string;
  speed: number;
  feeling: string;
}
interface Desk extends Work {
  ready: boolean;
  change(next: Partial<Work>): void;
  toast(message: string, undo?: () => void): void;
}
const DeskContext = createContext<Desk | null>(null);
export function useDesk() {
  const desk = useContext(DeskContext);
  if (!desk) throw new Error("useDesk belongs inside the studio");
  return desk;
}

const SCREENS: { path: string; name: string; icon: IconName; late?: boolean }[] = [
  { path: "/speak", name: "Speak", icon: "speak" },
  { path: "/voices", name: "Voices", icon: "voices" },
  { path: "/clone", name: "Clone", icon: "clone" },
  { path: "/library", name: "Library", icon: "library" },
  { path: "/transcribe", name: "Transcribe", icon: "write", late: true },
  { path: "/plan", name: "Plan", icon: "plan", late: true },
];

export function Studio({ owner, children }: { owner: string; children: ReactNode }) {
  const [client] = useState(makeClient);
  const place = `vocabbia:${owner}`; // Two people can share one browser.
  const [work, setWork] = useState<Work>({ draft: "", speed: 1, feeling: "" });
  const [ready, setReady] = useState(false);
  const [notice, setNotice] = useState<{ message: string; undo?: () => void }>();
  const bubble = useRef<HTMLDivElement>(null);
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);

  useEffect(() => {
    try {
      const kept = JSON.parse(localStorage.getItem(place) ?? "null");
      if (kept) setWork((now) => ({ ...now, ...kept }));
    } catch {} // Storage can be switched off. Then drafts last as long as the tab.
    setReady(true);
  }, [place]);
  useEffect(() => {
    if (!ready) return;
    try {
      localStorage.setItem(place, JSON.stringify(work));
    } catch {}
  }, [place, ready, work]);

  const change = useCallback((next: Partial<Work>) => setWork((now) => ({ ...now, ...next })), []);
  const toast = useCallback((message: string, undo?: () => void) => {
    setNotice({ message, undo });
    bubble.current?.showPopover();
    clearTimeout(timer.current);
    timer.current = setTimeout(() => bubble.current?.hidePopover(), undo ? 8000 : 4000);
  }, []);
  const desk = useMemo(() => ({ ...work, ready, change, toast }), [work, ready, change, toast]);

  return (
    <QueryClientProvider client={client}>
      <DeskContext value={desk}>
        <div className="studio">
          <Side />
          <main id="main" className="screen">
            {children}
          </main>
        </div>
        <div ref={bubble} popover="manual" className="toast">
          <span role="status">{notice?.message}</span>
          {notice?.undo && (
            <button
              type="button"
              onClick={() => {
                notice.undo?.();
                bubble.current?.hidePopover();
              }}
            >
              Undo
            </button>
          )}
        </div>
        <SoundTrouble />
      </DeskContext>
    </QueryClientProvider>
  );
}

function SoundTrouble() {
  const { problem } = useSound();
  const { toast } = useDesk();
  useEffect(() => {
    if (problem) toast(problem);
  }, [problem, toast]);
  return null;
}

function Side() {
  const path = usePathname();
  const sheet = useRef<HTMLDivElement>(null);
  const { data: me } = useMe();
  useEffect(() => {
    if (me && !me.plan) location.assign("/unlock"); // It ended while this tab was open.
  }, [me]);
  // biome-ignore lint/correctness/useExhaustiveDependencies: runs when the screen changes.
  useEffect(() => {
    if (sheet.current?.matches(":popover-open")) sheet.current.hidePopover();
    return stop; // Leaving a screen stops its sound.
  }, [path]);
  const link = (s: (typeof SCREENS)[number]) => (
    <Link
      key={s.path}
      href={s.path}
      className={s.late ? "late" : ""}
      aria-current={path === s.path ? "page" : undefined}
    >
      <Icon name={s.icon} />
      {s.name}
    </Link>
  );
  return (
    <aside className="side">
      <Link href="/speak" className="logo px-3 font-logo text-3xl leading-none">
        Vocabbia
      </Link>
      <nav aria-label="Studio">
        {SCREENS.map(link)}
        <button type="button" className="more" popoverTarget="more">
          <Icon name="more" />
          More
        </button>
      </nav>
      <div ref={sheet} id="more" popover="auto" className="sheet">
        {SCREENS.filter((s) => s.late).map((s) => link({ ...s, late: false }))}
      </div>
      {me?.plan && (
        <Link href="/plan" className="meter">
          <small>Credits left</small>
          <b>{number(me.credits.available)}</b>
          <span className="bar" aria-hidden="true">
            <i style={{ width: `${(me.credits.available / me.plan.monthly_credits) * 100}%` }} />
          </span>
          <small>{day(me.plan.period_ends_at)}</small>
        </Link>
      )}
    </aside>
  );
}
const day = (date: string) =>
  `Until ${new Date(date).toLocaleDateString("en-IN", { day: "numeric", month: "long" })}`;

/** Screens that make things wait here for the plan's limits. */
export function WithPlan({ children }: { children: ReactNode }) {
  const { data: me, error, refetch } = useMe();
  if (error && !me)
    return (
      <div className="page">
        <h1>Vocabbia isn’t answering</h1>
        <p>Your work is safe. Check your connection and try again.</p>
        <button type="button" className="btn main justify-self-start" onClick={() => refetch()}>
          Try again
        </button>
      </div>
    );
  return me?.plan ? children : null; // Without a plan, Side has already begun to leave.
}
