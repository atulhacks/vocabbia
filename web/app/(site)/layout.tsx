import Link from "next/link";
import type { ReactNode } from "react";
import { person } from "@/lib/server";
import { SiteLinks } from "@/ui/site/links";

export default async function Layout({ children }: { children: ReactNode }) {
  const who = await person().catch(() => null);
  return (
    <div className="app site">
      <header className="docs-top">
        <Link href="/" className="logo font-logo leading-none">
          Vocabbia
        </Link>
        <span />
        <Link href={who ? "/speak" : "/sign-in"} className="btn ghost">
          {who ? "Open the studio" : "Sign in"}
        </Link>
      </header>
      <main id="main" className="docs-page">
        {children}
      </main>
      <SiteLinks />
    </div>
  );
}
