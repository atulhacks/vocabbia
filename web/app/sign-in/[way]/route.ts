import { cookies } from "next/headers";
import { cookie, FLOW, go, site, waysIn } from "@/lib/server";

const random = () => Buffer.from(crypto.getRandomValues(new Uint8Array(32))).toString("base64url");

/**
 * Sends someone to Telegram or Google. What we must check when they return is kept in a short-lived
 * cookie.
 */
export async function GET(_: Request, { params }: RouteContext<"/sign-in/[way]">) {
  const { way } = await params;
  const ways = await waysIn();
  const doors: Record<string, { client?: string; at: string; more: Record<string, string> }> = {
    telegram: {
      client: ways.telegram_client_id,
      at: "https://oauth.telegram.org/auth",
      more: { scope: "openid profile" },
    },
    google: {
      client: ways.google_client_id,
      at: "https://accounts.google.com/o/oauth2/v2/auth",
      more: { scope: "openid email profile", prompt: "select_account" },
    },
  };
  const door = Object.hasOwn(doors, way) ? doors[way] : undefined;
  if (!door?.client) return go("/sign-in");
  const state = random();
  const verifier = random();
  const digest = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(verifier));
  (await cookies()).set(FLOW, `${way}.${state}.${verifier}`, { ...cookie, maxAge: 600 });
  const to = new URL(door.at);
  to.search = new URLSearchParams({
    client_id: door.client,
    redirect_uri: `${site()}/sign-in/${way}/back`,
    response_type: "code",
    state,
    code_challenge: Buffer.from(digest).toString("base64url"),
    code_challenge_method: "S256",
    ...door.more,
  }).toString();
  return new Response(null, { status: 303, headers: { Location: to.href } });
}
