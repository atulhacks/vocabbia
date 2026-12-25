"use client";
import { ask } from "./api";

export interface Offer {
  id: string;
  name: string;
  price: number; // In paise, each month.
  monthly_credits: number;
  max_voices: number;
  max_characters_per_job: number;
  api: boolean;
  room: boolean;
}
export interface Billing {
  open: boolean;
  test: boolean;
  key_id: string;
  plans: Offer[];
  current: null | {
    plan: string;
    paid: boolean;
    stars: boolean;
    until: string;
    cancelled: boolean;
    failing: boolean;
    subscription_id?: string;
  };
  payments: {
    id: string;
    amount: number;
    refunded: number;
    test: boolean;
    receipt?: string;
    paid_at: string;
  }[];
}

export const rupees = (paise: number) =>
  (paise / 100).toLocaleString("en-IN", {
    style: "currency",
    currency: "INR",
    minimumFractionDigits: paise % 100 ? 2 : 0,
  });

/** Roughly how long this many characters take to say. */
export function talk(credits: number) {
  const minutes = credits / 900;
  return minutes < 55
    ? `${Math.round(minutes / 5) * 5} minutes`
    : `${Math.round(minutes / 60)} hours`;
}

export async function billing(action = "", body?: unknown): Promise<Billing> {
  const answer = await ask(`/api/billing${action && `?do=${action}`}`, {
    method: action ? "POST" : "GET",
    ...(body !== undefined && {
      body: JSON.stringify(body),
      headers: { "Content-Type": "application/json" },
    }),
  });
  return answer.json();
}

interface Checkout {
  open(): void;
  on(event: string, then: (said: { error?: { description?: string } }) => void): void;
}
declare global {
  interface Window {
    Razorpay?: new (options: object) => Checkout;
  }
}

let loading: Promise<void> | undefined;
/** Razorpay's own checkout. Card numbers go to Razorpay and never to us. */
function load() {
  loading ??= new Promise<void>((done, fail) => {
    const script = document.createElement("script");
    script.src = "https://checkout.razorpay.com/v1/checkout.js";
    script.onload = () => done();
    script.onerror = () => {
      loading = undefined; // So pressing the button again really tries again.
      script.remove();
      fail(new Error("checkout"));
    };
    document.head.append(script);
  });
  return loading;
}

export const BLOCKED =
  "The payment window could not open. Check your connection, or switch off your ad blocker for this page.";

/** Opens the checkout. True once someone has paid, false when they closed it. */
export async function pay(o: {
  key: string;
  subscription: string;
  description: string;
  email?: string;
  changeCard?: boolean;
}): Promise<boolean> {
  await load();
  const Razorpay = window.Razorpay;
  if (!Razorpay) throw new Error("checkout");
  return new Promise((done) => {
    new Razorpay({
      key: o.key,
      subscription_id: o.subscription,
      name: "Vocabbia",
      description: o.description,
      ...(o.email && { prefill: { email: o.email } }),
      ...(o.changeCard && { subscription_card_change: true }),
      theme: { color: "#2a1633" },
      handler: () => done(true),
      modal: { ondismiss: () => done(false) },
    }).open();
  });
}

/** Waits for our server to hear from Razorpay. What the browser says about a payment is not proof. */
export async function settled(good: (b: Billing) => boolean): Promise<Billing | null> {
  for (let tries = 0; tries < 20; tries++) {
    const now = await billing("refresh").catch(() => null);
    if (now && good(now)) return now;
    await new Promise((next) => setTimeout(next, tries < 5 ? 1_000 : 3_000));
  }
  return null;
}
