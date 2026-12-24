import { cookies } from "next/headers";
import { backend, FLOW, go, keepSession, site } from "@/lib/server";

/** Google sends people back here with a one-time code. */
export async function GET(request: Request) {
  const jar = await cookies();
  const [state, verifier] = jar.get(FLOW)?.value.split(".") ?? [];
  jar.delete(FLOW);
  const query = new URL(request.url).searchParams;
  if (query.get("error") === "access_denied") return go("/sign-in");
  const code = query.get("code");
  if (!code || !state || query.get("state") !== state) return go("/sign-in?problem=again");
  const answer = await backend("/internal/sign-in/google", {
    method: "POST",
    body: JSON.stringify({ code, verifier, redirect_uri: `${site()}/sign-in/google/back` }),
  });
  if (answer.status === 409) return go("/sign-in?problem=taken");
  if (!answer.ok) return go("/sign-in?problem=again");
  await keepSession(answer);
  return go("/speak");
}
