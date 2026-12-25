import Link from "next/link";
import type { ReactNode } from "react";
import { person } from "@/lib/server";
import { DocsNav } from "@/ui/docs/nav";

export const metadata = {
  title: { default: "Documentation", template: "%s · Vocabbia documentation" },
  description: "Give your own app a voice with the Vocabbia API.",
};

export default async function Layout({ children }: { children: ReactNode }) {
  const who = await person().catch(() => null);
  return (
    <div className="app docs">
      <header className="docs-top">
        <Link href="/" className="logo font-logo leading-none">
          Vocabbia
        </Link>
        <span>Documentation</span>
        <Link href={who?.active ? "/keys" : "/sign-in"} className="btn ghost">
          {who?.active ? "Your keys" : "Sign in"}
        </Link>
      </header>
      <DocsNav />
      <main id="main" className="docs-page">
        {children}
      </main>
    </div>
  );
}
