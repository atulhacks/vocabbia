"use client";
import { QueryClientProvider } from "@tanstack/react-query";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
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
import { get, type Job, makeClient, Problem, say, useJobs, useMe, useVoices } from "@/lib/api";
import { number, spokenWords } from "@/lib/languages";
import { stop, useSound } from "@/lib/sound";
import { Finder, type Group, screensFor, useFindKey } from "./finder";
import { Icon, type IconName } from "./icons";
import { Item, Logo, onWear, TopBar, useMenu, wear } from "./shell";
import type { Theme } from "./theme";

/** What someone was doing. Kept in this browser, so nothing typed is lost. */
interface Work {
  draft: string;
  voice?: string;
  speed: number;
  volume: number;
  feeling: string;
  format: "mp3" | "wav";
  language: string; // Empty means it is worked out from the script.
  model: string;
  plain: boolean; // Numbers and symbols as they are written.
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

type Screen = { path: string; name: string; icon: IconName; short?: string };
const MENU: [string, Screen[]][] = [
  [
    "Create",
    [
      { path: "/speak", name: "Text to speech", icon: "speak", short: "Speak" },
      { path: "/transcribe", name: "Speech to text", icon: "write" },
    ],
  ],
  [
    "Voices",
    [
      { path: "/voices", name: "Voice library", icon: "voices", short: "Voices" },
      { path: "/clone", name: "Clone a voice", icon: "clone", short: "Clone" },
      { path: "/words", name: "Pronunciation", icon: "words" },
    ],
  ],
  [
    "Manage",
    [
      { path: "/library", name: "History", icon: "clock", short: "History" },
      { path: "/keys", name: "Developers", icon: "key" },
      { path: "/usage", name: "Usage", icon: "chart" },
      { path: "/plan", name: "Plan", icon: "plan" },
    ],
  ],
];
const SCREENS = MENU.flatMap(([, screens]) => screens);

export interface Account {
  workspace: string;
  name: string;
  detail: string;
  photo?: string;
  theme: string;
  narrow: boolean; // The menu shows only its icons.
  staff?: "support" | "admin";
}

export function Studio({ account, children }: { account: Account; children: ReactNode }) {
  const [client] = useState(makeClient);
  const place = `vocabbia:${account.workspace}`; // Two people can share one browser.
  const [work, setWork] = useState<Work>({
    draft: "",
    speed: 1,
    volume: 1,
    feeling: "",
    format: "mp3",
    language: "",
    model: "3.6",
    plain: false,
  });
  const [ready, setReady] = useState(false);
  const [finding, setFinding] = useState(false);
  useFindKey(setFinding);
  const menu = useMenu(account.narrow);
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
        <div className="app" data-menu={menu.narrow ? "narrow" : undefined}>
          <Menu account={account} narrow={menu.narrow} />
          <TopBar home="/speak" menu={menu} find={() => setFinding(true)} />
          <main id="main" className="min-w-0">
            {children}
          </main>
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
          {finding && <Everything staff={!!account.staff} close={() => setFinding(false)} />}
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

/** Puts earlier work back into the editor, with the voice it was made with. */
export function useReopen() {
  const { change, toast } = useDesk();
  const router = useRouter();
  return async (id: string) => {
    try {
      const whole = await get<Job>(`/jobs/${id}`);
      change({ draft: whole.text ?? "", ...(whole.voice_id && { voice: whole.voice_id }) });
      router.push("/speak");
      return true;
    } catch (error) {
      toast(say(error));
      return false;
    }
  };
}

/** Every screen, voice and earlier piece of work, in one search. */
function Everything({ staff, close }: { staff: boolean; close: () => void }) {
  const router = useRouter();
  const { change } = useDesk();
  const reopen = useReopen();
  const [text, setText] = useState("");
  const voices = useVoices({ search: text, limit: 5 }, !!text);
  const jobs = useJobs({ search: text, limit: text ? 5 : 3 });
  const screens = [
    ...SCREENS,
    { path: "/settings", name: "Settings", icon: "gear" as const },
    ...(staff ? [{ path: "/admin", name: "Admin panel", icon: "team" as const }] : []),
  ];
  const work: Group = {
    name: text ? "Your work" : "Your latest work",
    finds: (jobs.data?.pages[0]?.items ?? [])
      .filter((j) => j.status !== "cancelled")
      .map((j) => ({
        id: j.id,
        icon: j.kind === "speech" ? "speak" : "write",
        name: spokenWords(j.title) || "No words were heard",
        detail: new Date(j.created_at).toLocaleDateString("en-IN", {
          day: "numeric",
          month: "short",
        }),
        go: () => void reopen(j.id),
      })),
  };
  const people: Group = {
    name: "Speak with",
    finds: (voices.data?.pages[0]?.items ?? []).map((v) => ({
      id: v.id,
      icon: "voices",
      name: v.name,
      detail: v.tagline || v.description,
      go: () => {
        change({ voice: v.id });
        router.push("/speak");
      },
    })),
  };
  const places = screensFor(screens, router.push);
  return (
    <Finder
      hint="Search screens, voices and your work"
      late={setText}
      busy={voices.isFetching || jobs.isFetching}
      close={close}
      groups={text ? [places, people, work] : [work, places]}
    />
  );
}

function Menu({ account, narrow }: { account: Account; narrow: boolean }) {
  const { draft, change, toast } = useDesk();
  const router = useRouter();
  const path = usePathname();
  const pages = useRef<HTMLDivElement>(null);
  const { data: me } = useMe();
  useEffect(() => {
    if (me && !me.plan) location.assign("/unlock"); // It ended while this tab was open.
  }, [me]);
  // biome-ignore lint/correctness/useExhaustiveDependencies: runs when the screen changes.
  useEffect(() => {
    if (pages.current?.matches(":popover-open")) pages.current.hidePopover();
    return stop; // Leaving a screen stops its sound.
  }, [path]);
  const link = (s: Screen, name = s.name) => (
    <Item
      key={s.path}
      to={s.path}
      name={name}
      icon={s.icon}
      here={path === s.path}
      narrow={narrow}
    />
  );
  const fresh = () => {
    if (draft.trim()) {
      change({ draft: "" });
      toast("Started a new script.", () => change({ draft }));
    }
    router.push("/speak");
  };
  return (
    <aside className="menu" id="menu">
      <Logo to="/speak" narrow={narrow} />
      <button type="button" className="btn main make" title="New script" onClick={fresh}>
        <Icon name="plus" />
        <span className="name">New script</span>
      </button>
      <nav aria-label="Studio">
        {MENU.map(([title, screens]) => (
          <div key={title} className="contents">
            <p>{title}</p>
            {screens.map((s) => link(s))}
          </div>
        ))}
      </nav>
      <nav className="tabs" aria-label="Main screens">
        {SCREENS.filter((s) => s.short).map((s) => link(s, s.short))}
        <button type="button" popoverTarget="pages">
          <Icon name="more" />
          More
        </button>
      </nav>
      <div className="foot">
        {me?.plan && (
          <Link href="/usage" className="credits">
            <span>
              Credits left <b>{number(me.credits.available)}</b>
            </span>
            <span className="bar" aria-hidden="true">
              <i
                style={{
                  width: `${Math.min(100, (me.credits.available / me.plan.monthly_credits) * 100)}%`,
                }}
              />
            </span>
          </Link>
        )}
        <button type="button" className="me" popoverTarget="pages" aria-label="Your account">
          <Photo account={account} />
          <span className="who">
            <span className="clip font-semibold">{account.name}</span>
            <small>{me?.plan ? `${me.plan.name} plan` : account.detail}</small>
          </span>
          <Icon name="updown" />
        </button>
      </div>
      <div ref={pages} id="pages" popover="auto" className="pages">
        <div className="only-phone">{SCREENS.filter((s) => !s.short).map((s) => link(s))}</div>
        {link({ path: "/settings", name: "Settings", icon: "gear" })}
        {account.staff && link({ path: "/admin", name: "Admin panel", icon: "team" })}
        <Themes theme={account.theme} />
        <SignOut />
      </div>
    </aside>
  );
}

export const Photo = ({ account }: { account: Account }) =>
  account.photo ? (
    // biome-ignore lint/performance/noImgElement: a small picture from Telegram, already the right size.
    <img className="photo" src={account.photo} alt="" referrerPolicy="no-referrer" />
  ) : (
    <span className="photo" aria-hidden="true">
      {[...account.name][0]?.toUpperCase()}
    </span>
  );

export function Themes({ theme }: { theme: string }) {
  const [now, setNow] = useState<Theme | string>(theme);
  useEffect(() => onWear(setNow), []);
  return (
    // biome-ignore lint/a11y/useSemanticElements: these are buttons, not form fields.
    <div className="themes" role="group" aria-label="Appearance">
      {(["system", "light", "dark"] as const).map((t) => (
        <button key={t} type="button" aria-pressed={now === t} onClick={() => wear(t)}>
          {t === "system" ? "System" : t === "light" ? "Light" : "Dark"}
        </button>
      ))}
    </div>
  );
}

export const SignOut = () => (
  <form action="/sign-out" method="post">
    <button type="submit">
      <Icon name="out" />
      Sign out
    </button>
  </form>
);

/** The frame of one screen: its name and actions on top, the work below. */
export function View({
  title,
  actions,
  children,
}: {
  title: string;
  actions?: ReactNode;
  children: ReactNode;
}) {
  return (
    <div className="view">
      <header className="head">
        <h1>{title}</h1>
        {actions}
      </header>
      {children}
    </div>
  );
}

/** Screens that make things wait here for the plan's limits. */
export function WithPlan({ children }: { children: ReactNode }) {
  const { data: me, error, refetch } = useMe();
  if (error instanceof Problem && error.code === "workspace_suspended")
    return (
      <div className="grid min-h-[60svh] place-content-center justify-items-center gap-3 p-6 text-center">
        <h1>Your workspace is paused</h1>
        <p className="lead">Please contact support. Your voices and history are kept.</p>
      </div>
    );
  if (error && !me)
    return (
      <div className="grid min-h-[60svh] place-content-center justify-items-center gap-3 p-6 text-center">
        <h1>Vocabbia isn’t answering</h1>
        <p className="lead">Your work is safe. Check your connection and try again.</p>
        <button type="button" className="btn main" onClick={() => refetch()}>
          Try again
        </button>
      </div>
    );
  return me?.plan ? children : null; // Without a plan, the menu has already begun to leave.
}
