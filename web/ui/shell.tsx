"use client";
import Link from "next/link";
import { type ReactNode, useState } from "react";
import { BiaFlat } from "./bia-flat";
import { FindButton } from "./finder";
import { Icon, type IconName } from "./icons";
import { setMenu, setTheme, type Theme } from "./theme";

/** The menu's width, kept in a cookie so the server draws it right the first time. */
export function useMenu(first: boolean) {
  const [narrow, setNarrow] = useState(first);
  const turn = () => {
    setNarrow(!narrow);
    void setMenu(!narrow);
  };
  return { narrow, turn };
}

export const Logo = ({ to, narrow, mark }: { to: string; narrow?: boolean; mark?: string }) => (
  <Link href={to} className="logo" title={narrow ? "Vocabbia" : undefined}>
    <BiaFlat width="26" height="26" />
    <span className="name font-logo">Vocabbia</span>
    {mark && <span className="mark">{mark}</span>}
  </Link>
);

export const Item = ({
  to,
  name,
  icon,
  here,
  narrow,
  count,
}: {
  to: string;
  name: string;
  icon: IconName;
  here: boolean;
  narrow?: boolean;
  count?: number;
}) => (
  <Link href={to} aria-current={here ? "page" : undefined} title={narrow ? name : undefined}>
    <Icon name={icon} />
    <span className="name">{name}</span>
    {!!count && (
      <span className="count">
        {count}
        <span className="sr-only"> waiting</span>
      </span>
    )}
  </Link>
);

/** The bar above every screen: the menu's width, the search, and light or dark. */
export function TopBar({
  home,
  menu,
  find,
  children,
}: {
  home: string;
  menu: ReturnType<typeof useMenu>;
  find(): void;
  children?: ReactNode;
}) {
  return (
    <div className="topbar">
      <button
        type="button"
        className="tap only-desk"
        aria-expanded={!menu.narrow}
        aria-controls="menu"
        aria-label="Menu with names"
        title={menu.narrow ? "Open the menu" : "Make the menu narrow"}
        onClick={menu.turn}
      >
        <Icon name="side" />
      </button>
      <i className="rule only-desk" />
      <Logo to={home} />
      <FindButton open={find} />
      <span className="mr-auto" />
      {children}
      <Shade />
    </div>
  );
}

const CHANGED = "vocabbia-theme";
/** Shows it at once, remembers it, and tells the other switch on the page. */
export function wear(theme: Theme) {
  const root = document.documentElement;
  if (theme === "system") delete root.dataset.theme;
  else root.dataset.theme = theme;
  dispatchEvent(new CustomEvent(CHANGED, { detail: theme }));
  void setTheme(theme);
}
export function onWear(hear: (theme: Theme) => void) {
  const listen = (e: Event) => hear((e as CustomEvent<Theme>).detail);
  addEventListener(CHANGED, listen);
  return () => removeEventListener(CHANGED, listen);
}

const Shade = () => (
  <button
    type="button"
    className="tap shade"
    aria-label="Switch between light and dark"
    title="Light or dark"
    onClick={() => {
      const now =
        document.documentElement.dataset.theme ??
        (matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light");
      wear(now === "dark" ? "light" : "dark");
    }}
  >
    <Icon name="shade" />
  </button>
);
