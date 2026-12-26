import Link from "next/link";

const LINKS = [
  ["/about", "About"],
  ["/pricing", "Pricing"],
  ["/docs", "Developers"],
  ["/contact", "Contact"],
  ["/report", "Report a voice"],
  ["/terms", "Terms"],
  ["/privacy", "Privacy"],
  ["/refunds", "Refunds"],
] as const;

export const SiteLinks = () => (
  <footer className="site-links">
    <nav aria-label="About Vocabbia">
      {LINKS.map(([href, name]) => (
        <Link key={href} href={href}>
          {name}
        </Link>
      ))}
    </nav>
  </footer>
);
