"use client";
import { useState } from "react";
import { act, type Money, money, PAID, planName, useList, when } from "@/lib/admin";
import { say } from "@/lib/api";
import { Choice, SearchBox, useFilters } from "../filters";
import { Trouble } from "../parts";
import { View } from "../studio";
import { useOffice } from "./frame";
import { Ask, CustomerLink, Grid, More, Nothing, Tag, TestMoney, Waiting } from "./parts";

export function Payments() {
  const { now, set, clear, any } = useFilters("search", "provider", "refunded");
  const list = useList<Money>("/payments", now);
  const items = list.data?.pages.flatMap((p) => p.items);
  return (
    <View title="Payments">
      <div className="work">
        <div className="col wide">
          <div className="sift">
            <SearchBox
              value={now.search}
              change={(v) => set("search", v)}
              label="Customer or payment ID"
            />
            <Choice
              label="Paid with"
              value={now.provider}
              change={(v) => set("provider", v)}
              options={[
                ["", "Paid any way"],
                ["razorpay", PAID.razorpay],
                ["telegram_stars", PAID.telegram_stars],
              ]}
            />
            <Choice
              label="Refunds"
              value={now.refunded}
              change={(v) => set("refunded", v)}
              options={[
                ["", "All payments"],
                ["true", "Refunded only"],
              ]}
            />
          </div>
          <Trouble>{list.error && say(list.error)}</Trouble>
          {items ? (
            items.length ? (
              <PaymentTable items={items} named />
            ) : (
              <Nothing any={any} clear={clear} none="No payments yet" />
            )
          ) : (
            !list.error && <Waiting />
          )}
          <More list={list} />
        </div>
      </div>
    </View>
  );
}

export function PaymentTable({ items, named }: { items: Money[]; named?: boolean }) {
  const { boss } = useOffice();
  const [refunding, setRefunding] = useState<Money>();
  return (
    <>
      <Grid
        name="Payments"
        heads={[
          ...(named ? ["Customer"] : []),
          { name: "Amount", num: true },
          "Status",
          "Plan",
          "Date",
          "Payment ID",
          { name: "Refund", hidden: true },
        ]}
      >
        {items.map((p) => (
          <tr key={p.id}>
            {named && (
              <th scope="row">
                <CustomerLink id={p.customer_id} name={p.customer} />
              </th>
            )}
            <td className="num" data-label="Amount">
              {money(p.amount, p.currency)}
            </td>
            <td data-label="Status">
              <span className="tags">
                {p.refunded >= p.amount ? (
                  <Tag>Refunded</Tag>
                ) : p.refunded ? (
                  <Tag tone="warm">{money(p.refunded, p.currency)} refunded</Tag>
                ) : (
                  <Tag tone="good">Paid</Tag>
                )}
                {p.test && <TestMoney />}
              </span>
            </td>
            <td data-label="Plan">
              {planName(p.plan)} <small>{PAID[p.provider]}</small>
            </td>
            <td data-label="Date">
              <time dateTime={p.paid_at}>{when(p.paid_at, true)}</time>
            </td>
            <td data-label="Payment ID">
              <code className="clip id" title={p.reference}>
                {p.reference}
              </code>
            </td>
            <td className="num">
              {boss && p.refunded < p.amount && (
                <button
                  type="button"
                  className="btn plain small"
                  aria-label={`Refund ${money(p.amount, p.currency)} to ${p.customer}`}
                  onClick={() => setRefunding(p)}
                >
                  Refund
                </button>
              )}
            </td>
          </tr>
        ))}
      </Grid>
      {refunding && <Refund of={refunding} close={() => setRefunding(undefined)} />}
    </>
  );
}

function Refund({ of: p, close }: { of: Money; close(): void }) {
  const left = p.amount - p.refunded;
  const stars = p.currency === "XTR";
  const [text, setText] = useState(String(stars ? left : left / 100));
  const [key] = useState(() => crypto.randomUUID()); // Pressing twice returns the money once.
  const amount = Math.round(Number(text) * (stars ? 1 : 100));
  const fine = amount > 0 && amount <= left;
  const whole = amount === left;
  return (
    <Ask
      title={`Refund ${p.customer}`}
      lead={
        <>
          {money(p.amount, p.currency)} paid on {when(p.paid_at)}
          {p.refunded > 0 && `, of which ${money(p.refunded, p.currency)} already went back`}.
          {p.test ? " This was test money." : " It can’t be undone."}
        </>
      }
      button={fine ? `Refund ${money(amount, p.currency)}` : "Refund"}
      danger
      ready={fine}
      run={(reason) => act("POST", `/payments/${p.id}/refund`, { amount, reason, key })}
      done={fine ? `${money(amount, p.currency)} is on its way back.` : ""}
      close={close}
    >
      <label className="knob">
        <span className="label">
          {stars ? "Stars" : "Amount in rupees"}
          <output>Most: {money(left, p.currency)}</output>
        </span>
        <input
          className="field"
          type="number"
          inputMode="decimal"
          min={stars ? left : 0.01}
          max={stars ? left : left / 100}
          step={stars ? 1 : 0.01}
          readOnly={stars}
          value={text}
          onChange={(e) => setText(e.target.value)}
        />
      </label>
      <p className="notice">
        {!p.current
          ? "The month this paid for is over, so no plan changes."
          : whole
            ? "Their plan closes at once and won’t renew."
            : "Their plan stays open. Refund all of it to close the plan."}
      </p>
    </Ask>
  );
}
