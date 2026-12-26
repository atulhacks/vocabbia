"use client";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { type FormEvent, useEffect, useRef, useState } from "react";
import { get, say, send, useAccents, useVoice, type Voice } from "@/lib/api";
import { countryName, languageName, placeName } from "@/lib/languages";
import { choices, look } from "@/lib/looks";
import { stop } from "@/lib/sound";
import { useFilters } from "../filters";
import { Icon } from "../icons";
import { Trouble } from "../parts";
import { useDesk, View } from "../studio";
import { about, Browse, genderName, Hear, Save } from "../voices";

const copyLink = (
  <Link href="/clone" className="btn main">
    Clone a voice
  </Link>
);

export function Voices() {
  const filters = useFilters("show", "search", "language", "gender", "accent");
  const [shown, setShown] = useState<Voice>();
  const [editing, setEditing] = useState<Voice>();
  const [window, setWindow] = useState<{ kind: "share" | "accent"; voice: Voice }>();
  return (
    <View title="Voice library" actions={copyLink}>
      <div className={shown ? "split" : "contents"}>
        <div className="work">
          <div className="col">
            <Browse filters={filters} open={setShown} chosen={shown?.id} empty={copyLink} />
          </div>
        </div>
        {shown && (
          <Details
            key={shown.id}
            first={shown}
            close={() => setShown(undefined)}
            edit={setEditing}
            more={(kind, voice) => setWindow({ kind, voice })}
          />
        )}
      </div>
      {window?.kind === "share" && (
        <Share voice={window.voice} close={() => setWindow(undefined)} />
      )}
      {window?.kind === "accent" && (
        <Teach voice={window.voice} close={() => setWindow(undefined)} />
      )}
      {editing && (
        <Edit
          voice={editing}
          close={() => setEditing(undefined)}
          gone={() => setShown(undefined)}
        />
      )}
    </View>
  );
}

function Details({
  first,
  close,
  edit,
  more,
}: {
  first: Voice;
  close: () => void;
  edit: (voice: Voice) => void;
  more: (kind: "share" | "accent", voice: Voice) => void;
}) {
  const client = useQueryClient();
  const voice = useVoice(first.id).data ?? first;
  const { change, toast, voice: chosen } = useDesk();
  const router = useRouter();
  const box = useRef<HTMLElement>(null);
  const native = voice.accents.filter((a) => a.native);
  const others = voice.accents.filter((a) => !a.native);
  const leave = async () => {
    try {
      await send("DELETE", `/voices/${voice.id}/share`);
      if (chosen === voice.id) change({ voice: undefined });
      await client.invalidateQueries({ queryKey: ["voices"] });
      toast(`${voice.name} is removed from your voices.`);
      close();
    } catch (error) {
      toast(say(error));
    }
  };
  useEffect(() => {
    box.current?.focus({ preventScroll: true });
    if (matchMedia("(max-width: 899px)").matches) box.current?.scrollIntoView();
  }, []);
  const copy = () =>
    navigator.clipboard.writeText(voice.id).then(
      () => toast("Voice ID copied."),
      () => toast("Copying is blocked here. Select the ID instead."),
    );
  return (
    <aside
      ref={box}
      tabIndex={-1}
      className="aside first outline-none"
      aria-label={`About ${voice.name}`}
    >
      <div className="flex justify-end gap-1">
        {voice.owner !== "mine" ? (
          <Save voice={voice} />
        ) : (
          <button type="button" className="btn plain" onClick={() => edit(voice)}>
            Edit
          </button>
        )}
        <button type="button" className="tap" aria-label="Close details" onClick={close}>
          <Icon name="close" />
        </button>
      </div>
      <div className="card-top">
        <Hear voice={voice} />
        <h2>{voice.name}</h2>
        <p className="lead">
          {voice.tagline ||
            (voice.owner === "mine"
              ? "Your voice"
              : voice.owner === "shared"
                ? "Shared with you"
                : "")}
        </p>
      </div>
      <button
        type="button"
        className="btn main"
        onClick={() => {
          change({ voice: voice.id });
          router.push("/speak");
        }}
      >
        Use in Text to speech
      </button>
      {voice.owner === "mine" && (
        <div className="grid grid-cols-2 gap-2">
          <button type="button" className="btn ghost" onClick={() => more("share", voice)}>
            <Icon name="link" />
            Share
          </button>
          <button type="button" className="btn ghost" onClick={() => more("accent", voice)}>
            Add accent
          </button>
        </div>
      )}
      {voice.owner === "shared" && (
        <button type="button" className="btn ghost" onClick={leave}>
          Remove from my voices
        </button>
      )}
      <dl className="facts">
        {voice.description && voice.description !== about({ ...voice, description: "" }) && (
          <>
            <dt>Description</dt>
            <dd>{voice.description}</dd>
          </>
        )}
        <dt>Language</dt>
        <dd>{native[0] ? placeName(native[0].locale) : languageName(voice.language)}</dd>
        {others.length > 0 && (
          <>
            <dt>Also native in</dt>
            <dd>{others.map((a) => placeName(a.locale)).join(", ")}</dd>
          </>
        )}
        {voice.country && (
          <>
            <dt>From</dt>
            <dd>{countryName(voice.country)}</dd>
          </>
        )}
        {voice.gender && (
          <>
            <dt>Gender</dt>
            <dd>{genderName(voice.gender)}</dd>
          </>
        )}
        <dt>Voice ID</dt>
        <dd className="flex items-start gap-1">
          <code className="flex-1 pt-0.5">{voice.id}</code>
          <button type="button" className="tap -my-2" aria-label="Copy voice ID" onClick={copy}>
            <Icon name="copy" />
          </button>
        </dd>
      </dl>
    </aside>
  );
}

interface Shared {
  code?: string;
  people: number;
}

function Share({ voice, close }: { voice: Voice; close: () => void }) {
  const box = useRef<HTMLDialogElement>(null);
  const [agreed, setAgreed] = useState(false);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const client = useQueryClient();
  const { toast } = useDesk();
  const path = `/voices/${voice.id}/share`;
  const { data, error } = useQuery({
    queryKey: ["voice", voice.id, "share"],
    queryFn: () => get<Shared>(path),
  });
  useEffect(() => box.current?.showModal(), []);
  const link = data?.code && `${location.origin}/v/${data.code}`;
  const set = async (on: boolean) => {
    setBusy(true);
    setProblem("");
    try {
      await send(on ? "PUT" : "DELETE", path, on ? { agreed: true } : undefined);
      await client.invalidateQueries({ queryKey: ["voice", voice.id, "share"] });
      if (!on) toast("The link no longer works.");
    } catch (error) {
      setProblem(say(error));
    }
    setBusy(false);
  };
  return (
    <dialog ref={box} className="window" aria-labelledby="share-title" onClose={close}>
      <div>
        <h2 id="share-title">Share {voice.name}</h2>
        <p className="lead">
          Anyone with the link can speak with this voice, using their own credits. They can’t change
          it or hear what you made.
        </p>
        <Trouble>{problem || (error && say(error))}</Trouble>
        {link ? (
          <>
            <pre className="whitespace-pre-wrap break-all">{link}</pre>
            <p className="hint">
              {data.people === 0
                ? "Nobody has added it yet."
                : data.people === 1
                  ? "One person added it."
                  : `${data.people} people added it.`}
            </p>
            <div className="row">
              <button
                type="button"
                className="btn bad mr-auto"
                disabled={busy}
                onClick={() => void set(false)}
              >
                Stop sharing
              </button>
              <button
                type="button"
                className="btn main"
                onClick={() =>
                  navigator.clipboard.writeText(link).then(
                    () => toast("Link copied."),
                    () => toast("Copying is blocked here. Select the link instead."),
                  )
                }
              >
                <Icon name="copy" />
                Copy link
              </button>
            </div>
          </>
        ) : (
          data && (
            <>
              <label className="opt">
                <input
                  type="checkbox"
                  checked={agreed}
                  onChange={(e) => setAgreed(e.target.checked)}
                />
                <span>The speaker said yes to other people using this voice</span>
              </label>
              <div className="row justify-end">
                <button type="button" className="btn ghost" onClick={() => box.current?.close()}>
                  Cancel
                </button>
                <button
                  type="button"
                  className="btn main"
                  disabled={!agreed || busy}
                  onClick={() => void set(true)}
                >
                  Make a link
                </button>
              </div>
            </>
          )
        )}
      </div>
    </dialog>
  );
}

function Teach({ voice, close }: { voice: Voice; close: () => void }) {
  const box = useRef<HTMLDialogElement>(null);
  const [accent, setAccent] = useState("");
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const client = useQueryClient();
  const { toast } = useDesk();
  const { data, error } = useAccents();
  useEffect(() => box.current?.showModal(), []);
  const can = (data ?? [])
    .filter((a) => !voice.accents.some((has) => has.id === a.id))
    .sort((a, b) => placeName(a.locale).localeCompare(placeName(b.locale)));
  const teach = async (event: FormEvent) => {
    event.preventDefault();
    setBusy(true);
    setProblem("");
    try {
      await send("PUT", `/voices/${voice.id}/accents/${accent}`);
      await client.invalidateQueries({ queryKey: ["voices"] });
      await client.invalidateQueries({ queryKey: ["voice", voice.id] });
      toast(`${voice.name} learned a new accent.`);
      box.current?.close();
    } catch (error) {
      setProblem(say(error));
      setBusy(false);
    }
  };
  return (
    <dialog ref={box} className="window" aria-labelledby="teach-title" onClose={close}>
      <form onSubmit={teach}>
        <h2 id="teach-title">Add an accent to {voice.name}</h2>
        <p className="lead">
          It stays the same voice, and also sounds native in the new accent. A voice can have ten.
        </p>
        <label className="knob">
          <span className="label">Accent</span>
          <select
            className="field"
            required
            value={accent}
            onChange={(e) => setAccent(e.target.value)}
          >
            <option value="">Choose one</option>
            {can.map((a) => (
              <option key={a.id} value={a.id}>
                {placeName(a.locale)}: {a.name}
              </option>
            ))}
          </select>
        </label>
        <Trouble>{problem || (error && say(error))}</Trouble>
        <div className="row justify-end">
          <button type="button" className="btn ghost" onClick={() => box.current?.close()}>
            Cancel
          </button>
          <button type="submit" className="btn main" disabled={busy || !accent}>
            {busy ? "Learning…" : "Add accent"}
          </button>
        </div>
      </form>
    </dialog>
  );
}

export function Colours({ value, choose }: { value: string; choose: (id: string) => void }) {
  return (
    // biome-ignore lint/a11y/useSemanticElements: these are buttons, not form fields.
    <div className="swatches" role="group" aria-label="Colours">
      {choices.map(({ id, name }) => (
        <button
          key={id}
          type="button"
          aria-label={name}
          title={name}
          aria-pressed={id === value}
          onClick={() => choose(id)}
        >
          {[5, 4, 3, 2, 1].map((ring, i) => (
            <i key={ring} style={{ width: 16 + i * 5, background: look(id).rings[ring] }} />
          ))}
        </button>
      ))}
    </div>
  );
}

function Edit({ voice, close, gone }: { voice: Voice; close: () => void; gone: () => void }) {
  const box = useRef<HTMLDialogElement>(null);
  const [name, setName] = useState(voice.name);
  const [description, setDescription] = useState(voice.description);
  const [gender, setGender] = useState(voice.gender ?? "");
  const [colours, setColours] = useState(voice.look || "tangerine");
  const [sure, setSure] = useState(false);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const client = useQueryClient();
  const { toast, voice: chosen, change } = useDesk();
  useEffect(() => box.current?.showModal(), []);

  const work = async (doing: () => Promise<unknown>, done: string) => {
    setBusy(true);
    setProblem("");
    try {
      await doing();
      await client.invalidateQueries({ queryKey: ["voices"] });
      await client.invalidateQueries({ queryKey: ["voice", voice.id] });
      toast(done);
      box.current?.close();
    } catch (error) {
      setProblem(say(error));
      setBusy(false);
    }
  };
  const save = (event: FormEvent) => {
    event.preventDefault();
    void work(
      () =>
        send("PATCH", `/voices/${voice.id}`, {
          name: name.trim(),
          description: description.trim(),
          look: colours,
          ...(gender && { gender }),
        }),
      "Saved.",
    );
  };
  const remove = () =>
    work(async () => {
      stop();
      await send("DELETE", `/voices/${voice.id}`);
      if (chosen === voice.id) change({ voice: undefined });
      gone();
      client.removeQueries({ queryKey: ["voice", voice.id] });
    }, `${voice.name} is deleted.`);

  return (
    <dialog ref={box} className="window" aria-labelledby="edit-title" onClose={close}>
      {sure ? (
        <div>
          <h2 id="edit-title">Delete {voice.name}?</h2>
          <p className="lead">
            This can’t be undone. Audio you already made with this voice stays in your history.
          </p>
          <Trouble>{problem}</Trouble>
          <div className="row justify-end">
            <button type="button" className="btn ghost" onClick={() => setSure(false)}>
              Keep it
            </button>
            <button type="button" className="btn bad" disabled={busy} onClick={remove}>
              Delete voice
            </button>
          </div>
        </div>
      ) : (
        <form onSubmit={save}>
          <h2 id="edit-title">Edit voice</h2>
          <label className="knob">
            <span className="label">Name</span>
            <input
              className="field"
              value={name}
              maxLength={60}
              required
              onChange={(e) => setName(e.target.value)}
            />
          </label>
          <label className="knob">
            <span className="label">Description</span>
            <input
              className="field"
              value={description}
              maxLength={300}
              placeholder="Optional"
              onChange={(e) => setDescription(e.target.value)}
            />
          </label>
          <label className="knob">
            <span className="label">Gender</span>
            <select className="field" value={gender} onChange={(e) => setGender(e.target.value)}>
              {!voice.gender && <option value="">Not set</option>}
              <option value="feminine">Female</option>
              <option value="masculine">Male</option>
              <option value="gender_neutral">Neutral</option>
            </select>
          </label>
          <div className="knob">
            <span className="label">Colours</span>
            <Colours value={colours} choose={setColours} />
          </div>
          <Trouble>{problem}</Trouble>
          <div className="row">
            <button type="button" className="btn bad mr-auto" onClick={() => setSure(true)}>
              Delete
            </button>
            <button type="button" className="btn ghost" onClick={() => box.current?.close()}>
              Cancel
            </button>
            <button type="submit" className="btn main" disabled={busy || !name.trim()}>
              Save
            </button>
          </div>
        </form>
      )}
    </dialog>
  );
}
