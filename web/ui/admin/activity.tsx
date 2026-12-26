"use client";
import { type Note, said, useList, when } from "@/lib/admin";
import { say } from "@/lib/api";
import { Trouble } from "../parts";
import { View } from "../studio";
import { CustomerLink, Grid, More, Waiting } from "./parts";

export function Activity() {
  const list = useList<Note>("/activity", {});
  const items = list.data?.pages.flatMap((p) => p.items);
  return (
    <View title="Activity">
      <div className="work">
        <div className="col wide">
          <p className="lead">
            Everything the team changes is written here. Nobody can edit or delete it.
          </p>
          <Trouble>{list.error && say(list.error)}</Trouble>
          {!items && !list.error && <Waiting />}
          {items &&
            (items.length ? (
              <Grid name="Activity" heads={["What", "Reason", "Who", "Customer", "When"]}>
                {items.map((n) => (
                  <tr key={n.id}>
                    <th scope="row">{said(n)}</th>
                    <td data-label="Reason">{n.details.reason ?? <small>None given</small>}</td>
                    <td data-label="Who">{n.actor}</td>
                    <td data-label="Customer">
                      {n.customer_id && n.customer && (
                        <CustomerLink id={n.customer_id} name={n.customer} />
                      )}
                    </td>
                    <td data-label="When">{when(n.at, true)}</td>
                  </tr>
                ))}
              </Grid>
            ) : (
              <div className="empty">
                <h2>Nothing yet</h2>
              </div>
            ))}
          <More list={list} />
        </div>
      </div>
    </View>
  );
}
