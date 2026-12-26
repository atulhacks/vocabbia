"use client";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { ask, type Page } from "./api";
import { number } from "./languages";
import { rupees } from "./pay";

export interface Customer {
  id: string;
  name: string;
  email?: string;
  image?: string;
  telegram_id?: string;
  role: "customer" | "support" | "admin";
  suspended: boolean;
  tester: boolean;
  plan?: string;
  plan_name?: string;
  provider?: Provider;
  test: boolean;
  cancelled: boolean;
  failing: boolean;
  plan_until?: string;
  monthly_credits: number;
  credits: number;
  used: number;
  created_at: string;
}
export type Provider = "razorpay" | "telegram_stars" | "access_code";
export interface Money {
  id: string;
  reference: string;
  customer_id: string;
  customer: string;
  plan?: string;
  provider: Provider;
  currency: string;
  amount: number;
  refunded: number;
  test: boolean;
  current: boolean;
  paid_at: string;
}
export interface Note {
  id: number;
  action: string;
  actor: string;
  customer_id?: string;
  customer?: string;
  details: Record<string, string | number | boolean | undefined>;
  at: string;
}
export interface Dossier extends Customer {
  totals: { clips: number; characters: number; transcribed_seconds: number };
  keys: number;
  webhooks: number;
  payments: Money[];
  voices: {
    id: string;
    name: string;
    language: string;
    speaker?: string;
    speaker_name?: string;
    agreed_at?: string;
    guests: number;
    created_at: string;
  }[];
  work: {
    id: string;
    kind: string;
    source: string;
    status: string;
    credits?: number;
    error?: string;
    at: string;
  }[];
  credit_moves: { id: number; credits: number; reason: string; at: string }[];
  notes: Note[];
}
export interface Everyday {
  day: string;
  source: string;
  jobs: number;
  credits: number;
}
export interface Overview {
  test: boolean;
  monthly: { provider: Provider; plan: string; customers: number; amount: number }[];
  takings: { currency: string; recent: boolean; amount: number; refunded: number }[];
  everyone: number;
  new: number;
  new_before: number;
  on_codes: number;
  failing: number;
  suspended: number;
  jobs_today: number;
  failed_today: number;
  waiting: number;
  stuck_notices: number;
  worker: boolean;
  credits_sold: number;
  credits_for_sale: number;
  unread: number;
  usage: Everyday[];
}
export interface Code {
  id: string;
  hint: string;
  plan: string;
  days: number;
  note: string;
  redeemed_by?: string;
  redeemed_name?: string;
  redeemed_at?: string;
  expires_at?: string;
  revoked_at?: string;
  created_at: string;
}
export interface Mail {
  id: string;
  topic: "misuse" | "payment" | "privacy" | "help";
  name: string;
  email: string;
  details: string;
  link?: string;
  status: "open" | "actioned" | "dismissed";
  note?: string;
  customer_id?: string;
  customer?: string;
  voice?: string;
  owner_id?: string;
  owner?: string;
  at: string;
  closed_at?: string;
}
export interface Teammate {
  id: string;
  name: string;
  email?: string;
  role: "support" | "admin";
}

export const look = async <T>(path: string): Promise<T> => (await ask(`/api/admin${path}`)).json();
export const act = (method: string, path: string, body?: unknown) =>
  ask(`/api/admin${path}`, {
    method,
    ...(body !== undefined && {
      body: JSON.stringify(body),
      headers: { "Content-Type": "application/json" },
    }),
  });

/** Everything the panel shows is under one key, so one change can refresh all of it. */
export const useLook = <T>(path: string, on = true) =>
  useQuery({
    queryKey: ["admin", path],
    queryFn: () => look<T>(path),
    enabled: on,
    placeholderData: (before) => before,
  });

export const useList = <T>(path: string, filters: Record<string, string>) =>
  useInfiniteQuery({
    queryKey: ["admin", path, filters],
    queryFn: ({ pageParam }) => {
      const query = new URLSearchParams();
      for (const [name, value] of Object.entries({ ...filters, cursor: pageParam }))
        if (value) query.set(name, value);
      return look<Page<T>>(`${path}?${query}`);
    },
    initialPageParam: "",
    getNextPageParam: (page) => page.next_cursor || undefined,
    placeholderData: (before) => before,
  });

export const money = (amount: number, currency: string) =>
  currency === "XTR" ? `${number(amount)} Stars` : rupees(amount);
export const PLANS = [
  ["starter", "Starter"],
  ["creator", "Creator"],
  ["studio", "Studio"],
] as const;
export const planName = (id = "") => PLANS.find(([plan]) => plan === id)?.[1] ?? id;
export const PAID: Record<Provider, string> = {
  razorpay: "Razorpay",
  telegram_stars: "Telegram Stars",
  access_code: "Access code",
};
export const PLACE: Record<string, string> = { web: "Studio", telegram: "Telegram", api: "API" };

export const when = (date: string, time = false) =>
  new Date(date).toLocaleString("en-IN", {
    day: "numeric",
    month: "short",
    ...(new Date(date).getFullYear() !== new Date().getFullYear() && { year: "numeric" }),
    ...(time && { hour: "numeric", minute: "2-digit" }),
  });

/** What someone on the team did, as a sentence without their name. */
export function said({ action, details: d, customer }: Note): string {
  const who = customer || "a customer";
  switch (action) {
    case "customer.suspended":
      return `Suspended ${who}`;
    case "customer.restored":
      return `Opened ${who}’s workspace again`;
    case "customer.tester":
      return d.on ? `Let ${who} pay with test money` : `Stopped ${who} paying with test money`;
    case "credits.adjusted":
      return Number(d.credits) > 0
        ? `Gave ${who} ${number(Number(d.credits))} credits`
        : `Took ${number(-Number(d.credits))} credits from ${who}`;
    case "plan.given":
      return `Gave ${who} the ${planName(String(d.plan))} plan for ${d.days} days`;
    case "plan.ended":
      return `Ended ${who}’s ${planName(String(d.plan))} plan`;
    case "payment.refunded":
      return `Refunded ${money(Number(d.amount), String(d.currency))} to ${who}`;
    case "voice.removed":
      return `Removed one of ${who}’s voices`;
    case "team.changed":
      return d.role === "customer"
        ? `Took ${who} off the team`
        : `Made ${who} ${d.role === "admin" ? "an admin" : "a support member"}`;
    case "code.made":
      return `Made a ${planName(String(d.plan))} code for ${d.days} days${d.note ? `, for ${d.note}` : ""}`;
    case "customer.erased":
      return "Deleted an account and everything in it";
    case "message.actioned":
      return "Settled a message";
    case "message.dismissed":
      return "Closed a message without acting";
    case "message.open":
      return "Opened a message again";
    case "code.revoked":
      return "Revoked an access code";
  }
  return action;
}
