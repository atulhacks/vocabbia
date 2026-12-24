import Link from "next/link";
import { BiaFlat } from "@/ui/bia-flat";

export default function Missing() {
  return (
    <main className="grid min-h-svh place-content-center justify-items-center gap-5 p-6 text-center">
      <BiaFlat className="w-40" awake={false} />
      <h1 className="text-4xl">There’s nothing here</h1>
      <Link href="/" className="btn main">
        Go home
      </Link>
    </main>
  );
}
