import type { Metadata, Viewport } from "next";
import { Anek_Devanagari, Modak } from "next/font/google";
import type { ReactNode } from "react";
import "./globals.css";

const anek = Anek_Devanagari({
  subsets: ["latin", "devanagari"],
  axes: ["wdth"],
  variable: "--font-anek",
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

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="en" className={`${anek.variable} ${modak.variable}`}>
      <body className="font-sans antialiased">{children}</body>
    </html>
  );
}
