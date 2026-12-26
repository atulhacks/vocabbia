"use client";
import { useState } from "react";
import { act, type Mail, useList, when } from "@/lib/admin";
import { say } from "@/lib/api";
import { useFilters } from "../filters";
import { Trouble } from "../parts";
import { View } from "../studio";
import { useOffice } from "./frame";
import { Ask, CustomerLink, More, Nothing, Tag, Waiting } from "./parts";

const TOPIC: Record<Mail["topic"], string> = {
  misuse: "Misused voice",
  payment: "Payment",
  privacy: "Personal data",
  help: "Help",
};

export function Inbox() {
  const { now, set, clear } = useFilters("status");
  const status = now.status || "open";
  const list = useList<Mail>("/messages", { status: status === "all" ? "" : status });
  const items = list.data?.pages.flatMap((p) => p.items);
  return (
    <View title="Inbox">
      <div className="work">
        <div className="col">
          {/* biome-ignore lint/a11y/useSemanticElements: these are buttons, not form fields. */}
          <div className="tabline" role="group" aria-label="Show">
            {(
              [
                ["open", "Waiting"],
                ["closed", "Settled"],
                ["all", "All"],
              ] as const
            ).map(([value, name]) => (
              <button
                key={value}
                type="button"
                aria-pressed={status === value}
                onClick={() => set("status", value === "open" ? "" : value)}
              >
                {name}
              </button>
            ))}
          </div>
          <Trouble>{list.error && say(list.error)}</Trouble>
          {items ? (
            items.length ? (
              <div className="letters">
                {items.map((m) => (
                  <Message key={m.id} of={m} />
                ))}
              </div>
            ) : (
              <Nothing
                any={false}
                clear={clear}
                none={status === "open" ? "Nobody is waiting for an answer" : "Nothing here yet"}
              />
            )
          ) : (
            !list.error && <Waiting rows={4} />
          )}
          <More list={list} />
        </div>
      </div>
    </View>
  );
}

function Message({ of: m }: { of: Mail }) {
  const { boss } = useOffice();
  const [closing, setClosing] = useState<"actioned" | "dismissed">();
  const subject = encodeURIComponent(`Your message to Vocabbia: ${TOPIC[m.topic].toLowerCase()}`);
  const late = m.status === "open" && Date.now() - Date.parse(m.at) > 36 * 36e5;
  return (
    <article className="sheet-box">
      <header className="row justify-between">
        <div className="tags">
          <Tag tone={m.topic === "misuse" ? "bad" : "calm"}>{TOPIC[m.topic]}</Tag>
          {late && <Tag tone="warm">Answer soon</Tag>}
          {m.status !== "open" && <Tag tone="good">Settled</Tag>}
        </div>
        <small>{when(m.at, true)}</small>
      </header>
      <p className="letter">{m.details}</p>
      <dl className="facts plain">
        <dt>From</dt>
        <dd>
          {m.name},{" "}
          <a href={`mailto:${m.email}?subject=${subject}`} className="underline">
            {m.email}
          </a>
          {m.customer_id && m.customer && (
            <>
              {" "}
              (<CustomerLink id={m.customer_id} name={m.customer} />)
            </>
          )}
        </dd>
        {m.link && (
          <>
            <dt>Link</dt>
            <dd>
              <code>{m.link}</code>
            </dd>
          </>
        )}
        {m.owner_id && (
          <>
            <dt>The voice</dt>
            <dd>
              {m.voice}, made by <CustomerLink id={m.owner_id} name={m.owner || "a customer"} />
            </dd>
          </>
        )}
        {m.note && (
          <>
            <dt>What we did</dt>
            <dd>{m.note}</dd>
          </>
        )}
      </dl>
      {boss && m.status === "open" && (
        <div className="row">
          <button type="button" className="btn ghost small" onClick={() => setClosing("actioned")}>
            Mark as settled
          </button>
          <button type="button" className="btn plain small" onClick={() => setClosing("dismissed")}>
            Close without acting
          </button>
        </div>
      )}
      {closing && (
        <Ask
          title={closing === "actioned" ? "What did you do?" : "Close without acting?"}
          lead="Answer them by email first. This only records it here."
          button={closing === "actioned" ? "Mark as settled" : "Close"}
          run={(note) => act("PUT", `/messages/${m.id}`, { status: closing, note })}
          done="Saved."
          close={() => setClosing(undefined)}
        />
      )}
    </article>
  );
}
