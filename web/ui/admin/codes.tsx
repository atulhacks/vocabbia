"use client";
import { useQueryClient } from "@tanstack/react-query";
import { useRouter, useSearchParams } from "next/navigation";
import { type FormEvent, useEffect, useRef, useState } from "react";
import { act, type Code, PLANS, planName, useLook, when } from "@/lib/admin";
import { type Page, say } from "@/lib/api";
import { Choice } from "../filters";
import { Icon } from "../icons";
import { Trouble } from "../parts";
import { View } from "../studio";
import { useOffice } from "./frame";
import { Ask, CustomerLink, Grid, Tag, Waiting } from "./parts";

const open = (c: Code) =>
  !c.redeemed_at && !c.revoked_at && !(c.expires_at && new Date(c.expires_at) < new Date());

export function Codes() {
  const { boss } = useOffice();
  const { data, error } = useLook<Page<Code>>("/access-codes");
  const router = useRouter();
  const asked = useSearchParams().get("make") === "1"; // The menu opens this window too.
  const making = boss && asked;
  const [ending, setEnding] = useState<Code>();
  return (
    <View title="Access codes">
      <div className="work">
        <div className="col">
          <p className="lead">
            A code opens a plan without a payment. Each one works once, for one person.
          </p>
          <Trouble>{error && say(error)}</Trouble>
          {!data && !error && <Waiting />}
          {data &&
            (data.items.length ? (
              <Grid
                name="Access codes"
                heads={[
                  "For",
                  "State",
                  "Plan",
                  "Used by",
                  "Made",
                  { name: "Revoke", hidden: true },
                ]}
              >
                {data.items.map((c) => (
                  <tr key={c.id}>
                    <th scope="row">
                      <span className="clip">{c.note || "No note"}</span>
                      <small>
                        Ends in <code>{c.hint}</code>
                      </small>
                    </th>
                    <td data-label="State">
                      {c.redeemed_at ? (
                        <Tag>Used</Tag>
                      ) : c.revoked_at ? (
                        <Tag>Revoked</Tag>
                      ) : open(c) ? (
                        <Tag tone="good">Ready</Tag>
                      ) : (
                        <Tag>Too old</Tag>
                      )}
                    </td>
                    <td data-label="Plan">
                      {planName(c.plan)} <small>{c.days === 1 ? "1 day" : `${c.days} days`}</small>
                    </td>
                    <td data-label="Used by">
                      {c.redeemed_by && c.redeemed_at ? (
                        <>
                          <CustomerLink id={c.redeemed_by} name={c.redeemed_name || "Customer"} />{" "}
                          <small>{when(c.redeemed_at)}</small>
                        </>
                      ) : (
                        <small>Nobody yet</small>
                      )}
                    </td>
                    <td data-label="Made">{when(c.created_at)}</td>
                    <td className="num">
                      {boss && open(c) && (
                        <button
                          type="button"
                          className="btn plain small"
                          aria-label={`Revoke the code that ends in ${c.hint}`}
                          onClick={() => setEnding(c)}
                        >
                          Revoke
                        </button>
                      )}
                    </td>
                  </tr>
                ))}
              </Grid>
            ) : (
              <div className="empty">
                <h2>No codes yet</h2>
                <p>Make one for a friend, a tester or a customer who paid another way.</p>
              </div>
            ))}
        </div>
      </div>
      {making && <Make close={() => router.replace("/admin/codes", { scroll: false })} />}
      {ending && (
        <Ask
          title="Revoke this code?"
          lead={`The ${planName(ending.plan)} code that ends in ${ending.hint} stops working. This can’t be undone.`}
          button="Revoke code"
          danger
          reason={false}
          run={() => act("DELETE", `/access-codes/${ending.id}`)}
          done="The code no longer works."
          close={() => setEnding(undefined)}
        />
      )}
    </View>
  );
}

function Make({ close }: { close(): void }) {
  const box = useRef<HTMLDialogElement>(null);
  const [plan, setPlan] = useState("starter");
  const [days, setDays] = useState("30");
  const [note, setNote] = useState("");
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const client = useQueryClient();
  const { toast } = useOffice();
  useEffect(() => box.current?.showModal(), []);
  const save = async (event: FormEvent) => {
    event.preventDefault();
    setBusy(true);
    setProblem("");
    try {
      const answer = await act("POST", "/access-codes", {
        plan,
        days: Number(days),
        note: note.trim(),
      });
      setCode((await answer.json()).code);
      void client.invalidateQueries({ queryKey: ["admin"] });
    } catch (error) {
      setProblem(say(error));
      setBusy(false);
    }
  };
  return (
    <dialog ref={box} className="window" aria-labelledby="code-title" onClose={close}>
      {code ? (
        <div>
          <h2 id="code-title">Copy the code now</h2>
          <p className="lead">It is shown only this once.</p>
          <pre className="code">{code}</pre>
          <div className="row justify-end">
            <button type="button" className="btn ghost" onClick={() => box.current?.close()}>
              Done
            </button>
            <button
              type="button"
              className="btn main"
              onClick={() =>
                navigator.clipboard.writeText(code).then(
                  () => toast("Code copied."),
                  () => toast("Copying is blocked here. Select the code instead."),
                )
              }
            >
              <Icon name="copy" />
              Copy code
            </button>
          </div>
        </div>
      ) : (
        <form onSubmit={save}>
          <h2 id="code-title">Make an access code</h2>
          <div className="pair">
            {/* biome-ignore lint/a11y/noLabelWithoutControl: Choice draws the select. */}
            <label className="knob">
              <span className="label">Plan</span>
              <Choice label="Plan" value={plan} change={setPlan} options={[...PLANS]} />
            </label>
            <label className="knob">
              <span className="label">Days</span>
              <input
                className="field"
                type="number"
                inputMode="numeric"
                min={1}
                max={366}
                required
                value={days}
                onChange={(e) => setDays(e.target.value)}
              />
            </label>
          </div>
          <label className="knob">
            <span className="label">Who is it for?</span>
            <input
              className="field"
              maxLength={200}
              value={note}
              placeholder="Only the team sees this"
              onChange={(e) => setNote(e.target.value)}
            />
          </label>
          <Trouble>{problem}</Trouble>
          <div className="row justify-end">
            <button type="button" className="btn ghost" onClick={() => box.current?.close()}>
              Cancel
            </button>
            <button type="submit" className="btn main" disabled={busy}>
              Make code
            </button>
          </div>
        </form>
      )}
    </dialog>
  );
}
