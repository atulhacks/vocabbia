"use client";
import { useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { type FormEvent, useEffect, useRef, useState } from "react";
import { say, send, useVoice, type Voice } from "@/lib/api";
import { languageName } from "@/lib/languages";
import { choices, look } from "@/lib/looks";
import { stop } from "@/lib/sound";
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
  const [shown, setShown] = useState<Voice>();
  const [editing, setEditing] = useState<Voice>();
  return (
    <View title="Voice library" actions={copyLink}>
      <div className={shown ? "split" : "contents"}>
        <div className="work">
          <div className="col">
            <Browse open={setShown} chosen={shown?.id} empty={copyLink} />
          </div>
        </div>
        {shown && (
          <Details
            key={shown.id}
            first={shown}
            close={() => setShown(undefined)}
            edit={setEditing}
          />
        )}
      </div>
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
}: {
  first: Voice;
  close: () => void;
  edit: (voice: Voice) => void;
}) {
  const voice = useVoice(first.id).data ?? first;
  const { change, toast } = useDesk();
  const router = useRouter();
  const box = useRef<HTMLElement>(null);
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
        {voice.owner === "library" ? (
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
        <p className="lead">{voice.tagline || (voice.owner === "mine" ? "Your voice" : "")}</p>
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
      <dl className="facts">
        {voice.description && voice.description !== about({ ...voice, description: "" }) && (
          <>
            <dt>Description</dt>
            <dd>{voice.description}</dd>
          </>
        )}
        <dt>Language</dt>
        <dd>{languageName(voice.language)}</dd>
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
