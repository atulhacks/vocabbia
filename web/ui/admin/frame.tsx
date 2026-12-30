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
import { type Customer, type Overview, useList, useLook } from "@/lib/admin";
import { makeClient } from "@/lib/api";
import { Finder, screensFor, useFindKey } from "../finder";
import { Icon, type IconName } from "../icons";
import { Item, Logo, TopBar, useMenu } from "../shell";
import { type Account, Photo, SignOut, Themes } from "../studio";

const MENU: [string, { path: string; name: string; icon: IconName }[]][] = [
  [
    "",
    [
      { path: "/admin", name: "Overview", icon: "home" },
      { path: "/admin/inbox", name: "Inbox", icon: "inbox" },
    ],
  ],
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
const TABS = SCREENS.filter((s) => ["Overview", "Inbox", "Customers", "Payments"].includes(s.name));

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
  useFindKey(setFinding);
  const menu = useMenu(me.narrow);
  const office = useMemo(
    () => ({ boss: me.staff === "admin", own: me.workspace, toast }),
    [me.staff, me.workspace, toast],
  );
  return (
    <QueryClientProvider client={client}>
      <OfficeContext value={office}>
        <div className="app office" data-menu={menu.narrow ? "narrow" : undefined}>
          <Menu me={me} narrow={menu.narrow} />
          <TopBar home="/admin" menu={menu} find={() => setFinding(true)}>
            <Link href="/speak" className="btn ghost small only-desk">
              Open the studio
            </Link>
          </TopBar>
          <main id="main" className="min-w-0">
            {children}
          </main>
          <div ref={bubble} popover="manual" className="toast">
            <span role="status">{notice}</span>
          </div>
          {finding && <Everything close={() => setFinding(false)} />}
        </div>
      </OfficeContext>
    </QueryClientProvider>
  );
}

function Menu({ me, narrow }: { me: Account; narrow: boolean }) {
  const path = usePathname();
  const unread = useLook<Overview>("/overview?days=30").data?.unread;
  const more = useRef<HTMLDivElement>(null);
  // biome-ignore lint/correctness/useExhaustiveDependencies: runs when the screen changes.
  useEffect(() => {
    if (more.current?.matches(":popover-open")) more.current.hidePopover();
  }, [path]);
  const link = ({ path: to, name, icon }: (typeof SCREENS)[number]) => (
    <Item
      key={to}
      to={to}
      name={name}
      icon={icon}
      here={path === to || (to !== "/admin" && path.startsWith(`${to}/`))}
      narrow={narrow}
      count={to === "/admin/inbox" ? unread : undefined}
    />
  );
  return (
    <aside className="menu" id="menu">
      <Logo to="/admin" narrow={narrow} mark="Admin" />
      {me.staff === "admin" && (
        <Link href="/admin/codes?make=1" className="btn main make" title="Make a code">
          <Icon name="plus" />
          <span className="name">Make a code</span>
        </Link>
      )}
      <nav aria-label="Admin panel">
        {MENU.map(([title, screens]) => (
          <div key={title} className="contents">
            {title && <p>{title}</p>}
            {screens.map(link)}
          </div>
        ))}
      </nav>
      <nav className="tabs" aria-label="Main screens">
        {TABS.map(link)}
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
          <Icon name="updown" />
        </button>
      </div>
      <div ref={more} id="more" popover="auto" className="pages">
        <div className="only-phone">{SCREENS.filter((s) => !TABS.includes(s)).map(link)}</div>
        {link({ path: "/speak", name: "Back to the studio", icon: "back" })}
        <Themes theme={me.theme} />
        <SignOut />
      </div>
    </aside>
  );
}

/** Jump to a screen, or to anyone by name, email address, Telegram id or payment id. */
function Everything({ close }: { close: () => void }) {
  const router = useRouter();
  const [text, setText] = useState("");
  const people = useList<Customer>("/customers", { search: text, limit: "6" });
  return (
    <Finder
      hint="A name, email, Telegram ID or payment ID"
      late={setText}
      busy={people.isFetching}
      close={close}
      groups={[
        screensFor(SCREENS, router.push),
        {
          name: "Customers",
          finds: (people.data?.pages[0]?.items ?? []).map((c) => ({
            id: c.id,
            icon: "people",
            name: c.name,
            detail: c.email ?? (c.telegram_id ? `Telegram ${c.telegram_id}` : ""),
            go: () => router.push(`/admin/customers/${c.id}`),
          })),
        },
      ]}
    />
  );
}
