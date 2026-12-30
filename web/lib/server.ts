import "server-only";
import { cookies, headers } from "next/headers";
import { notFound, redirect } from "next/navigation";
import { cache } from "react";

/** Everything here runs on our server. The browser never sees the internal key or the API's address. */
const address = process.env.API_URL ?? "127.0.0.1:4000";
const API = address.includes("://") ? address : `http://${address}`; // Render gives only host:port.
const KEY =
  process.env.INTERNAL_KEY ?? (process.env.NODE_ENV === "production" ? "" : "dev-internal");
const production = process.env.NODE_ENV === "production";

// The __Host- prefix makes browsers refuse a copy set by any other site, or sent without HTTPS.
export const SESSION = production ? "__Host-vocabbia" : "vocabbia";
export const FLOW = production ? "__Host-vocabbia-signin" : "vocabbia-signin";
export const cookie = { httpOnly: true, secure: production, sameSite: "lax", path: "/" } as const;

export const site = () =>
  process.env.SITE_URL ?? process.env.RENDER_EXTERNAL_URL ?? "http://localhost:3000";

export async function backend(path: string, init: RequestInit & { session?: string } = {}) {
  const { session, ...rest } = init;
  const sent = new Headers(init.headers);
  sent.set("Authorization", `Bearer ${KEY}`);
  sent.set("X-Source", "web");
  if (session) sent.set("X-Session", session);
  if (typeof init.body === "string") sent.set("Content-Type", "application/json");
  // Kept in the consent record of a cloned voice.
  const from = (await headers()).get("cf-connecting-ip");
  if (from) sent.set("CF-Connecting-IP", from);
  return fetch(API + path, { ...rest, headers: sent, cache: "no-store" });
}

export const sessionToken = async () => (await cookies()).get(SESSION)?.value;

export interface Person {
  name: string;
  image?: string;
  email?: string; // Telegram does not share one.
  workspace_id: string;
  active: boolean; // Has a plan now.
  returning: boolean; // Has or had one.
  staff?: "support" | "admin"; // May open the admin panel.
}

/** Who is signed in, asked once per page. */
export const person = cache(async (): Promise<Person | null> => {
  const session = await sessionToken();
  if (!session) return null;
  const answer = await backend("/internal/session", { session });
  if (answer.status === 401) return null;
  if (!answer.ok) throw new Error(`The API answered ${answer.status}`);
  return answer.json();
});

/**
 * Someone with a plan, or nobody gets further. Every studio page asks this itself, because a
 * layout is not run again when someone moves between pages.
 */
export async function member(): Promise<Person> {
  const who = await person();
  if (!who) redirect("/sign-in");
  if (!who.active) redirect("/unlock");
  return who;
}

/** Someone on the team. To everyone else, the admin panel does not exist. It needs no plan. */
export async function staff() {
  const who = await person();
  if (!who) redirect("/sign-in");
  if (!who.staff) notFound();
  return { ...(await shown(who)), staff: who.staff };
}

/** What the studio's menu and settings show about this person. */
export const account = async () => shown(await member());

async function shown(who: Person) {
  const jar = await cookies();
  return {
    workspace: who.workspace_id,
    name: who.name,
    detail: who.email ?? "Telegram",
    photo: who.image,
    theme: jar.get("theme")?.value ?? "system",
    narrow: jar.get("menu")?.value === "narrow",
    staff: who.staff,
  };
}

export interface WaysIn {
  telegram_client_id?: string;
  google_client_id?: string;
  anyone: boolean;
}
export async function waysIn(): Promise<WaysIn> {
  const answer = await backend("/internal/sign-in");
  if (!answer.ok) throw new Error(`The API answered ${answer.status}`);
  return answer.json();
}

export async function keepSession(answer: Response) {
  const { token, expires_at } = (await answer.json()) as { token: string; expires_at: string };
  (await cookies()).set(SESSION, token, { ...cookie, expires: new Date(expires_at) });
}

/** Only our own pages may change anything. Other sites can make a browser send its cookies here. */
export function fromUs(request: Request) {
  const from = request.headers.get("sec-fetch-site");
  if (from) return from === "same-origin";
  const origin = request.headers.get("origin");
  return origin === new URL(site()).origin;
}

export const refuse = () =>
  Response.json(
    { error: { code: "invalid_request", message: "This request did not come from Vocabbia." } },
    { status: 403 },
  );

export const go = (path: string) =>
  new Response(null, { status: 303, headers: { Location: new URL(path, site()).href } });

/** What the API says about itself, so the documentation cannot disagree with it. */
export const apiDescription = cache(async (): Promise<ApiDescription | null> => {
  try {
    const answer = await fetch(`${API}/openapi.json`, { next: { revalidate: 300 } });
    return answer.ok ? await answer.json() : null;
  } catch {
    return null; // The guides still read well without it.
  }
});
export const apiAddress = async () =>
  (await apiDescription())?.servers?.[0]?.url ?? "https://api.example.com";

export interface Schema {
  $ref?: string;
  type?: string | string[];
  format?: string;
  description?: string;
  enum?: string[];
  items?: Schema;
  properties?: Record<string, Schema>;
  required?: string[];
  default?: unknown;
  minimum?: number;
  maximum?: number;
  minLength?: number;
  maxLength?: number;
  examples?: unknown[];
}
export interface Operation {
  operationId: string;
  summary: string;
  description?: string;
  tags?: string[];
  parameters?: {
    name: string;
    in: string;
    required?: boolean;
    description?: string;
    schema: Schema;
  }[];
  requestBody?: { content: Record<string, { schema: Schema }> };
  responses: Record<string, { description: string; content?: Record<string, { schema: Schema }> }>;
}
export interface ApiDescription {
  servers?: { url: string }[];
  paths: Record<string, Record<string, Operation>>;
  components: { schemas: Record<string, Schema> };
}
