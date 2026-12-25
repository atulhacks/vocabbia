"use client";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useRef } from "react";

const PAGES = [
  ["/docs", "Quickstart"],
  ["/docs/speech", "Speech"],
  ["/docs/voices", "Voices"],
  ["/docs/pronunciation", "Pronunciation"],
  ["/docs/transcription", "Transcription"],
  ["/docs/webhooks", "Webhooks"],
  ["/docs/errors", "Errors and limits"],
  ["/docs/reference", "API reference"],
] as const;

export function DocsNav() {
  const path = usePathname();
  const here = useRef<HTMLAnchorElement>(null);
  // biome-ignore lint/correctness/useExhaustiveDependencies: runs when the page changes.
  useEffect(() => {
    const link = here.current;
    const nav = link?.parentElement;
    if (link && nav) nav.scrollLeft = link.offsetLeft - 60; // On a phone the pages are one long row.
  }, [path]);
  return (
    <nav className="docs-nav" aria-label="Documentation">
      {PAGES.map(([to, name]) => (
        <Link
          key={to}
          href={to}
          ref={path === to ? here : undefined}
          aria-current={path === to ? "page" : undefined}
        >
          {name}
        </Link>
      ))}
    </nav>
  );
}
