"use client";
import { useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { type FormEvent, useEffect, useRef, useState } from "react";
import { say, send, useVoices, type Voice, type VoiceQuery } from "@/lib/api";
import { languageName, spoken } from "@/lib/languages";
import { choices, look, lookOf } from "@/lib/looks";
import { stop } from "@/lib/sound";
import { Portrait } from "../bia";
import { Icon } from "../icons";
import { Empty, PlayButton, Trouble } from "../parts";
import { useDesk } from "../studio";

const TABS: [string, VoiceQuery][] = [
  ["All", {}],
  ["Yours", { owner: "mine" }],
  ["Favourites", { favourites: true }],
];

export function Voices() {
  const [tab, setTab] = useState(0);
  const [typed, setTyped] = useState("");
  const [search, setSearch] = useState("");
  const [language, setLanguage] = useState("");
  const [editing, setEditing] = useState<Voice>();
  useEffect(() => {
    const wait = setTimeout(() => setSearch(typed.trim()), 250);
    return () => clearTimeout(wait);
  }, [typed]);
  const list = useVoices({ ...TABS[tab]?.[1], search, language, limit: 24 });
  const voices = list.data?.pages.flatMap((p) => p.items) ?? [];
  const clear = () => {
    setTyped("");
    setSearch("");
    setLanguage("");
    setTab(0);
  };

  return (
    <div className="page">
      <div className="page-head">
        <h1>Voices</h1>
        <Link href="/clone" className="btn main small">
          Copy a voice
        </Link>
      </div>
      <div className="tools">
        <input
          className="field"
          type="search"
          placeholder="Search by name or sound"
          aria-label="Search voices"
          value={typed}
          onChange={(e) => setTyped(e.target.value)}
        />
        <select
          className="field"
          aria-label="Language"
          value={language}
          onChange={(e) => setLanguage(e.target.value)}
        >
          <option value="">Every language</option>
          {spoken.map((l) => (
            <option key={l.code} value={l.code}>
              {l.name}
            </option>
          ))}
        </select>
        {/* biome-ignore lint/a11y/useSemanticElements: these are buttons, not form fields. */}
        <div className="chips" role="group" aria-label="Show">
          {TABS.map(([name], i) => (
            <button
              key={name}
              type="button"
              className="chip"
              aria-pressed={i === tab}
              onClick={() => setTab(i)}
            >
              {name}
            </button>
          ))}
        </div>
      </div>
      {list.error && <Trouble>{say(list.error)}</Trouble>}
      {voices.length > 0 ? (
        <div className="cards">
          {voices.map((v) => (
            <Card key={v.id} voice={v} edit={() => setEditing(v)} />
          ))}
        </div>
      ) : list.isPending || list.isPlaceholderData || list.error ? null : tab === 1 &&
        !search &&
        !language ? (
        <Empty
          title="No voices of your own yet"
          action={
            <Link href="/clone" className="btn main">
              Copy my voice
            </Link>
          }
        >
          It takes about ten seconds of talking to make one.
        </Empty>
      ) : tab === 2 && !search && !language ? (
        <Empty title="No favourites yet" face={look("rose")}>
          Tap the heart on a voice to keep it here.
        </Empty>
      ) : (
        <Empty
          title="Nothing matches that"
          face={look("night")}
          action={
            <button type="button" className="btn ghost" onClick={clear}>
              Show every voice
            </button>
          }
        >
          Try fewer words or another language.
        </Empty>
      )}
      {list.hasNextPage && (
        <button
          type="button"
          className="btn ghost justify-self-center"
          disabled={list.isFetchingNextPage}
          onClick={() => list.fetchNextPage()}
        >
          {list.isFetchingNextPage ? "Finding more…" : "Show more voices"}
        </button>
      )}
      {editing && <Edit voice={editing} close={() => setEditing(undefined)} />}
    </div>
  );
}

function Card({ voice, edit }: { voice: Voice; edit: () => void }) {
  const mine = voice.owner === "mine";
  const face = lookOf(voice);
  const router = useRouter();
  const client = useQueryClient();
  const { change, toast } = useDesk();
  const [loved, setLoved] = useState(voice.favourite);
  useEffect(() => setLoved(voice.favourite), [voice.favourite]);
  const love = async () => {
    setLoved(!loved);
    try {
      await send(loved ? "DELETE" : "PUT", `/voices/${voice.id}/favourite`);
      await client.invalidateQueries({ queryKey: ["voices"] });
    } catch (error) {
      setLoved(loved);
      toast(say(error));
    }
  };
  return (
    <article className="card" style={{ background: face.ground }}>
      <Portrait look={face} className="face" />
      {mine ? (
        <button type="button" className="corner" aria-label={`Change ${voice.name}`} onClick={edit}>
          <Icon name="more" />
        </button>
      ) : (
        <button
          type="button"
          className="corner"
          aria-pressed={loved}
          aria-label={`Favourite ${voice.name}`}
          onClick={love}
        >
          <Icon name="heart" />
        </button>
      )}
      <h2>{voice.name}</h2>
      <p>
        {mine ? "Your voice" : voice.description} {!mine && <br />}
        {!mine && languageName(voice.language)}
      </p>
      <div className="acts">
        <PlayButton
          small
          id={voice.id}
          source={`/api/v1/voices/${voice.id}/sample`}
          name={voice.name}
        />
        <button
          type="button"
          className="btn light small"
          onClick={() => {
            change({ voice: voice.id });
            router.push("/speak");
          }}
        >
          Use
        </button>
      </div>
    </article>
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

function Edit({ voice, close }: { voice: Voice; close: () => void }) {
  const box = useRef<HTMLDialogElement>(null);
  const [name, setName] = useState(voice.name);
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
      client.removeQueries({ queryKey: ["voice", voice.id] });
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
      () => send("PATCH", `/voices/${voice.id}`, { name: name.trim(), look: colours }),
      "Saved.",
    );
  };
  const remove = () =>
    work(async () => {
      stop();
      await send("DELETE", `/voices/${voice.id}`);
      if (chosen === voice.id) change({ voice: undefined });
    }, `${voice.name} is deleted.`);

  return (
    <dialog ref={box} className="window" aria-labelledby="edit-title" onClose={close}>
      {sure ? (
        <div>
          <h1 id="edit-title">Delete {voice.name}?</h1>
          <p>
            The voice is gone for good, and nobody can speak with it again. Things you made with it
            stay in your library.
          </p>
          <Trouble>{problem}</Trouble>
          <div className="row">
            <button type="button" className="btn main" onClick={() => setSure(false)}>
              Keep it
            </button>
            <button type="button" className="btn bad" disabled={busy} onClick={remove}>
              Delete for good
            </button>
          </div>
        </div>
      ) : (
        <form onSubmit={save}>
          <h1 id="edit-title">Change this voice</h1>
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
          <div className="knob">
            <span className="label">Colours</span>
            <Colours value={colours} choose={setColours} />
          </div>
          <Trouble>{problem}</Trouble>
          <div className="row">
            <button type="submit" className="btn main" disabled={busy || !name.trim()}>
              Save changes
            </button>
            <button type="button" className="btn ghost" onClick={() => box.current?.close()}>
              Cancel
            </button>
            <button type="button" className="btn bad small ml-auto" onClick={() => setSure(true)}>
              Delete
            </button>
          </div>
        </form>
      )}
    </dialog>
  );
}
