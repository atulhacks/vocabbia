"use client";
import { QueryClientProvider } from "@tanstack/react-query";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import {
  createContext,
  type KeyboardEvent,
  type ReactNode,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { type Customer, useList } from "@/lib/admin";
import { makeClient } from "@/lib/api";
import { Icon, type IconName } from "../icons";
import { type Account, Photo, SignOut, Themes } from "../studio";

const MENU: [string, { path: string; name: string; icon: IconName }[]][] = [
  ["", [{ path: "/admin", name: "Overview", icon: "home" }]],
  [
    "Customers",
    [
      { path: "/admin/customers", name: "Customers", icon: "people" },
      { path: "/admin/payments", name: "Payments", icon: "plan" },
      { path: "/admin/codes", name: "Access codes", icon: "ticket" },
    ],
  ],
  [
    "Running it",
    [
      { path: "/admin/cartesia", name: "Cartesia", icon: "speak" },
      { path: "/admin/activity", name: "Activity", icon: "clock" },
      { path: "/admin/team", name: "Team", icon: "team" },
    ],
  ],
];
const SCREENS = MENU.flatMap(([, screens]) => screens);

interface Office {
  boss: boolean; // An admin. Support can look, and change nothing.
  own: string;
  toast(message: string): void;
}
const OfficeContext = createContext<Office | null>(null);
export function useOffice() {
  const office = useContext(OfficeContext);
  if (!office) throw new Error("useOffice belongs inside the admin panel");
  return office;
}

export function Panel({ me, children }: { me: Account; children: ReactNode }) {
  const [client] = useState(makeClient);
  const [notice, setNotice] = useState("");
  const [finding, setFinding] = useState(false);
  const bubble = useRef<HTMLDivElement>(null);
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
  const toast = useCallback((message: string) => {
    setNotice(message);
    bubble.current?.showPopover();
    clearTimeout(timer.current);
    timer.current = setTimeout(() => bubble.current?.hidePopover(), 4500);
  }, []);
  useEffect(() => {
    const open = (e: globalThis.KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        setFinding(true);
      }
    };
    addEventListener("keydown", open);
    return () => removeEventListener("keydown", open);
  }, []);
  const office = useMemo(
    () => ({ boss: me.staff === "admin", own: me.workspace, toast }),
    [me.staff, me.workspace, toast],
  );
  return (
    <QueryClientProvider client={client}>
      <OfficeContext value={office}>
        <div className="app office">
          <Menu me={me} find={() => setFinding(true)} />
          <main id="main" className="min-w-0">
            {children}
          </main>
          <div ref={bubble} popover="manual" className="toast">
            <span role="status">{notice}</span>
          </div>
          {finding && <Find close={() => setFinding(false)} />}
        </div>
      </OfficeContext>
    </QueryClientProvider>
  );
}

function Menu({ me, find }: { me: Account; find: () => void }) {
  const path = usePathname();
  const more = useRef<HTMLDivElement>(null);
  // biome-ignore lint/correctness/useExhaustiveDependencies: runs when the screen changes.
  useEffect(() => {
    if (more.current?.matches(":popover-open")) more.current.hidePopover();
  }, [path]);
  const link = ({ path: to, name, icon }: (typeof SCREENS)[number]) => (
    <Link
      key={to}
      href={to}
      aria-current={
        path === to || (to !== "/admin" && path.startsWith(`${to}/`)) ? "page" : undefined
      }
    >
      <Icon name={icon} />
      {name}
    </Link>
  );
  return (
    <aside className="menu">
      <Link href="/admin" className="logo font-logo leading-none">
        Vocabbia <span className="mark">Admin</span>
      </Link>
      <button type="button" className="find-open" onClick={find}>
        <Icon name="search" />
        <span>Search</span>
        <kbd>⌘K</kbd>
      </button>
      <nav aria-label="Admin panel">
        {MENU.map(([title, screens]) => (
          <div key={title} className="contents">
            {title && <p>{title}</p>}
            {screens.map(link)}
          </div>
        ))}
      </nav>
      <nav className="tabs" aria-label="Main screens">
        {SCREENS.slice(0, 3).map(link)}
        <button type="button" onClick={find}>
          <Icon name="search" />
          Search
        </button>
        <button type="button" popoverTarget="more">
          <Icon name="more" />
          More
        </button>
      </nav>
      <div className="foot">
        <button type="button" className="me" popoverTarget="more" aria-label="Your account">
          <Photo account={me} />
          <span className="who">
            <span className="clip font-semibold">{me.name}</span>
            <small>{me.staff === "admin" ? "Admin" : "Support, can only look"}</small>
          </span>
          <Icon name="open" />
        </button>
      </div>
      <div ref={more} id="more" popover="auto" className="pages">
        <div className="only-phone">{SCREENS.slice(3).map(link)}</div>
        {link({ path: "/speak", name: "Back to the studio", icon: "back" })}
        <Themes theme={me.theme} />
        <SignOut />
      </div>
    </aside>
  );
}

/** Jump to a screen, or to anyone by name, email address, Telegram id or payment id. */
function Find({ close }: { close: () => void }) {
  const box = useRef<HTMLDialogElement>(null);
  const [text, setText] = useState("");
  const [late, setLate] = useState(""); // What was typed, once the typing stops.
  const [at, setAt] = useState(0);
  const router = useRouter();
  useEffect(() => box.current?.showModal(), []);
  useEffect(() => {
    const wait = setTimeout(() => setLate(text.trim()), 200);
    return () => clearTimeout(wait);
  }, [text]);
  const people = useList<Customer>("/customers", { search: late, limit: "6" });
  const typed = text.trim().toLowerCase();
  const options = [
    ...SCREENS.filter((s) => s.name.toLowerCase().includes(typed)).map((s) => ({
      to: s.path,
      icon: s.icon,
      name: s.name,
      detail: "Screen",
    })),
    ...(people.data?.pages[0]?.items ?? []).map((c) => ({
      to: `/admin/customers/${c.id}`,
      icon: "people" as IconName,
      name: c.name,
      detail: c.email ?? (c.telegram_id ? `Telegram ${c.telegram_id}` : "Customer"),
    })),
  ];
  const chosen = Math.min(at, options.length - 1);
  const go = (to?: string) => {
    if (!to) return;
    router.push(to);
    box.current?.close();
  };
  const keys = (e: KeyboardEvent) => {
    if (e.nativeEvent.isComposing || e.keyCode === 229) return; // Still choosing a letter.
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      const step = e.key === "ArrowDown" ? 1 : -1;
      setAt((chosen + step + options.length) % (options.length || 1));
    } else if (e.key === "Enter") {
      e.preventDefault();
      go(options[chosen]?.to);
    }
  };
  return (
    // biome-ignore lint/a11y/useKeyWithClickEvents: Escape closes a dialog by itself.
    <dialog
      ref={box}
      className="window finder"
      aria-label="Search the admin panel"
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
            aria-activedescendant={options[chosen] ? `found-${chosen}` : undefined}
            placeholder="A name, email, Telegram ID or payment ID"
            value={text}
            onChange={(e) => {
              setText(e.target.value);
              setAt(0);
            }}
            onKeyDown={keys}
          />
        </div>
        <div id="found" role="listbox" aria-label="Results" className="found">
          {options.map((o, i) => (
            // biome-ignore lint/a11y/useKeyWithClickEvents: the search box handles the keys.
            // biome-ignore lint/a11y/useFocusableInteractive: focus stays in the search box.
            <div
              key={o.to}
              id={`found-${i}`}
              role="option"
              aria-selected={i === chosen}
              ref={(el) => {
                if (i === chosen) el?.scrollIntoView({ block: "nearest" });
              }}
              onMouseMove={() => setAt(i)}
              onClick={() => go(o.to)}
            >
              <Icon name={o.icon} />
              <span className="clip">{o.name}</span>
              <small className="clip">{o.detail}</small>
            </div>
          ))}
          {!options.length && !people.isFetching && <p className="hint">Nobody matches that.</p>}
        </div>
      </div>
    </dialog>
  );
}
