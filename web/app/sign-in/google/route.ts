import { cookies } from "next/headers";
import { cookie, FLOW, go, site, waysIn } from "@/lib/server";

const random = () => Buffer.from(crypto.getRandomValues(new Uint8Array(32))).toString("base64url");

/** Sends someone to Google. What we must check when they return is kept in a short-lived cookie. */
export async function GET() {
  const { google_client_id } = await waysIn();
  if (!google_client_id) return go("/sign-in?problem=setup");
  const state = random();
  const verifier = random();
  const digest = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(verifier));
  (await cookies()).set(FLOW, `${state}.${verifier}`, { ...cookie, maxAge: 600 });
  const to = new URL("https://accounts.google.com/o/oauth2/v2/auth");
  to.search = new URLSearchParams({
    client_id: google_client_id,
    redirect_uri: `${site()}/sign-in/google/back`,
    response_type: "code",
    scope: "openid email profile",
    state,
    code_challenge: Buffer.from(digest).toString("base64url"),
    code_challenge_method: "S256",
    prompt: "select_account",
  }).toString();
  return new Response(null, { status: 303, headers: { Location: to.href } });
}
