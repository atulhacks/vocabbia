"use client";
import { type Customer, PLANS, useList, when } from "@/lib/admin";
import { say } from "@/lib/api";
import { number } from "@/lib/languages";
import { Choice, SearchBox, useFilters } from "../filters";
import { Trouble } from "../parts";
import { View } from "../studio";
import {
  CustomerLink,
  Grid,
  More,
  Nothing,
  paidWith,
  State,
  Tag,
  TestMoney,
  Waiting,
} from "./parts";

export function Customers() {
  const { now, set, clear, any } = useFilters("search", "state", "plan");
  const list = useList<Customer>("/customers", now);
  const items = list.data?.pages.flatMap((p) => p.items);
  return (
    <View title="Customers">
      <div className="work">
        <div className="col wide">
          <div className="sift">
            <SearchBox
              value={now.search}
              change={(v) => set("search", v)}
              label="Name, email, Telegram ID or payment ID"
            />
            <Choice
              label="State"
              value={now.state}
              change={(v) => set("state", v)}
              options={[
                ["", "Everyone"],
                ["paying", "Paying"],
                ["code", "On a code"],
                ["none", "No plan"],
                ["failing", "Payment failing"],
                ["suspended", "Suspended"],
              ]}
            />
            <Choice
              label="Plan"
              value={now.plan}
              change={(v) => set("plan", v)}
              options={[["", "Any plan"], ...PLANS]}
            />
          </div>
          <Trouble>{list.error && say(list.error)}</Trouble>
          {items ? (
            items.length ? (
              <CustomerTable items={items} />
            ) : (
              <Nothing any={any} clear={clear} none="No customers yet" />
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

export const CustomerTable = ({ items }: { items: Customer[] }) => (
  <Grid
    name="Customers"
    heads={[
      "Customer",
      "State",
      "Plan",
      { name: "Credits left", num: true },
      { name: "Used in 30 days", num: true },
      "Joined",
    ]}
  >
    {items.map((c) => (
      <tr key={c.id} className="go">
        <th scope="row">
          <CustomerLink id={c.id} name={c.name} />
          <small className="clip">
            {c.email ?? (c.telegram_id ? `Telegram ${c.telegram_id}` : "")}
          </small>
        </th>
        <td data-label="State">
          <span className="tags">
            <State of={c} />
            {c.test && <TestMoney />}
            {c.role !== "customer" && <Tag tone="warm">Team</Tag>}
          </span>
        </td>
        <td data-label="Plan">
          {c.plan_name ? (
            <>
              {c.plan_name} <small>{paidWith(c)}</small>
            </>
          ) : (
            <small>None</small>
          )}
        </td>
        <td className="num" data-label="Credits left">
          {c.plan ? number(c.credits) : "0"}
        </td>
        <td className="num" data-label="Used in 30 days">
          {number(c.used)}
        </td>
        <td data-label="Joined">{when(c.created_at)}</td>
      </tr>
    ))}
  </Grid>
);
