"use client";
import { number } from "@/lib/languages";
import { rupees, talk } from "@/lib/pay";

export interface Price {
  id: string;
  name: string;
  amount: number;
  stars: number;
  credits: number;
  max_voices: number;
  max_characters_per_job: number;
  api: boolean;
}

export const Prices = ({ items }: { items: Price[] }) => (
  <div className="price-list">
    {items.map((p) => (
      <section key={p.id} aria-label={p.name}>
        <h2>{p.name}</h2>
        <p>
          <b>{rupees(p.amount)}</b> a month
          {p.stars > 0 && (
            <small className="hint block">or {number(p.stars)} Stars in Telegram</small>
          )}
        </p>
        <ul>
          <li>{number(p.credits)} credits a month</li>
          <li>About {talk(p.credits)} of speech</li>
          <li>{p.max_voices} cloned voices</li>
          <li>Up to {number(p.max_characters_per_job)} characters at a time</li>
          <li>Website and Telegram bot</li>
          {p.api && <li>API for your own apps</li>}
        </ul>
      </section>
    ))}
  </div>
);
