import { cookies } from "next/headers";
import { backend, FLOW, go, keepSession, site } from "@/lib/server";

/** Telegram and Google send people back here with a one-time code. */
export async function GET(request: Request, { params }: RouteContext<"/sign-in/[way]/back">) {
  const { way } = await params;
  const jar = await cookies();
  const [began, state, verifier] = jar.get(FLOW)?.value.split(".") ?? [];
  jar.delete(FLOW);
  const query = new URL(request.url).searchParams;
  if (query.get("error") === "access_denied") return go("/sign-in");
  const code = query.get("code");
  // The way must match too, so a code from one service is never shown to the other.
  if (!code || !state || began !== way || query.get("state") !== state)
    return go("/sign-in?problem=again");
  const answer = await backend(`/internal/sign-in/${began}`, {
    method: "POST",
    body: JSON.stringify({ code, verifier, redirect_uri: `${site()}/sign-in/${began}/back` }),
  });
  if (answer.status === 409) return go("/sign-in?problem=taken");
  if (!answer.ok) return go("/sign-in?problem=again");
  await keepSession(answer);
  return go("/speak");
}
