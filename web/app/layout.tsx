import type { Metadata, Viewport } from "next";
import { Anek_Devanagari, Geist, Geist_Mono, Modak } from "next/font/google";
import { cookies } from "next/headers";
import type { ReactNode } from "react";
import "./globals.css";

const anek = Anek_Devanagari({
  subsets: ["latin", "devanagari"],
  axes: ["wdth"],
  variable: "--font-anek",
});
// The studio is small, dense text, which Anek is too tall for. Anek still draws Devanagari there.
const work = Geist({ subsets: ["latin", "latin-ext"], variable: "--font-work" });
const code = Geist_Mono({
  subsets: ["latin"],
  variable: "--font-code",
  preload: false,
  adjustFontFallback: false,
});
const modak = Modak({ weight: "400", subsets: ["latin"], variable: "--font-modak" });

export const metadata: Metadata = {
  title: { default: "Vocabbia", template: "%s · Vocabbia" },
  description: "Type anything. Hear it in your voice.",
  robots: { index: false }, // Until launch.
};
export const viewport: Viewport = {
  themeColor: [
    { media: "(prefers-color-scheme: light)", color: "#ffb8d4" },
    { media: "(prefers-color-scheme: dark)", color: "#7a1b52" },
  ],
};

export default async function RootLayout({ children }: { children: ReactNode }) {
  const theme = (await cookies()).get("theme")?.value;
  return (
    <html
      lang="en"
      data-theme={theme === "light" || theme === "dark" ? theme : undefined}
      className={`${anek.variable} ${work.variable} ${code.variable} ${modak.variable}`}
    >
      <body className="font-sans antialiased">{children}</body>
    </html>
  );
}
