"use client";
import { BiaFlat } from "@/ui/bia-flat";

export default function Broken({ reset }: { reset: () => void }) {
  return (
    <main className="grid min-h-svh place-content-center justify-items-center gap-5 p-6 text-center">
      <BiaFlat className="w-40" />
      <h1 className="text-4xl">Something went wrong on our side</h1>
      <p>Your work is safe. Please try again.</p>
      <button type="button" className="btn main" onClick={reset}>
        Try again
      </button>
    </main>
  );
}
