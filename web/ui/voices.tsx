"use client";
import { useQueryClient } from "@tanstack/react-query";
import { type ReactNode, useEffect, useState } from "react";
import { say, send, useAccents, useVoices, type Voice, type VoiceQuery } from "@/lib/api";
import { languageName, placeName, spoken } from "@/lib/languages";
import { look, lookOf } from "@/lib/looks";
import { toggle, useSound } from "@/lib/sound";
import { Portrait } from "./bia";
import { Icon } from "./icons";
import { Empty, Trouble } from "./parts";
import { useDesk } from "./studio";

export const genderName = (gender?: string) =>
  gender === "masculine" ? "Male" : gender === "feminine" ? "Female" : gender ? "Neutral" : "";
/** What a voice is like, in a few words. */
export const about = (v: Voice) =>
  v.owner === "library"
    ? v.tagline || v.description
    : v.description || (v.owner === "mine" ? "Your voice" : "Shared with you");

/** What it speaks, with where it is from when that is known. */
export const from = (v: Voice) => {
  const home = v.accents.find((a) => a.native)?.locale;
  return home ? placeName(home) : languageName(v.language);
};

/** The voice's picture, which plays its sample when pressed. */
export function Hear({ voice }: { voice: Voice }) {
  const sound = useSound();
  const on = sound.id === voice.id;
  return (
    <button
      type="button"
      className={`hear ${on ? "on" : ""}`}
      aria-label={on ? `Stop ${voice.name}` : `Play ${voice.name}`}
      onClick={() => toggle(voice.id, `/api/v1/voices/${voice.id}/sample`)}
    >
      <Portrait look={lookOf(voice)} className="face" />
      <i>
        <Icon name={on ? (sound.playing ? "stop" : "wait") : "play"} />
      </i>
    </button>
  );
}

export function Save({ voice }: { voice: Voice }) {
  const [saved, setSaved] = useState(voice.favourite);
  const client = useQueryClient();
  const { toast } = useDesk();
  useEffect(() => setSaved(voice.favourite), [voice.favourite]);
  const press = async () => {
    setSaved(!saved);
    try {
      await send(saved ? "DELETE" : "PUT", `/voices/${voice.id}/favourite`);
      await client.invalidateQueries({ queryKey: ["voices"] });
    } catch (error) {
      setSaved(saved);
      toast(say(error));
    }
  };
  return (
    <button
      type="button"
      className="tap"
      aria-pressed={saved}
      aria-label={`Save ${voice.name}`}
      title={saved ? "Saved" : "Save"}
      onClick={press}
    >
      <Icon name="heart" />
    </button>
  );
}

const TABS: [string, VoiceQuery][] = [
  ["Explore", { owner: "library" }],
  ["My voices", { owner: "mine" }],
  ["Shared with me", { owner: "shared" }],
  ["Saved", { favourites: true }],
];

/** Search, filters and the list. Used by the library, and by the window that picks a voice. */
export function Browse({
  open,
  chosen,
  empty,
  start = 0,
}: {
  open: (voice: Voice) => void;
  chosen?: string;
  empty?: ReactNode;
  start?: number;
}) {
  const [tab, setTab] = useState(start);
  const [typed, setTyped] = useState("");
  const [search, setSearch] = useState("");
  const [language, setLanguage] = useState("");
  const [gender, setGender] = useState("");
  const [accent, setAccent] = useState("");
  const places = [
    ...new Set(
      (useAccents().data ?? []).filter((a) => a.language === language).map((a) => a.locale),
    ),
  ];
  useEffect(() => {
    const wait = setTimeout(() => setSearch(typed.trim()), 250);
    return () => clearTimeout(wait);
  }, [typed]);
  const list = useVoices({ ...TABS[tab]?.[1], search, language, gender, accent, limit: 40 });
  const voices = list.data?.pages.flatMap((p) => p.items) ?? [];
  const filtered = !!(search || language || gender || accent);
  const clear = () => {
    setTyped("");
    setSearch("");
    setLanguage("");
    setGender("");
    setAccent("");
  };

  return (
    <>
      <div className="find">
        <div className="search">
          <Icon name="search" />
          <input
            className="field"
            type="search"
            placeholder="Search by name or describe a voice"
            aria-label="Search voices"
            value={typed}
            onChange={(e) => setTyped(e.target.value)}
          />
        </div>
        <div className="filters">
          <select
            className="field"
            aria-label="Language"
            value={language}
            onChange={(e) => {
              setLanguage(e.target.value);
              setAccent("");
            }}
          >
            <option value="">Any language</option>
            {spoken.map((l) => (
              <option key={l.code} value={l.code}>
                {l.name}
              </option>
            ))}
          </select>
          {places.length > 1 && (
            <select
              className="field"
              aria-label="Accent"
              value={accent}
              onChange={(e) => setAccent(e.target.value)}
            >
              <option value="">Any accent</option>
              {places.map((p) => (
                <option key={p} value={p}>
                  {placeName(p)}
                </option>
              ))}
            </select>
          )}
          <select
            className="field"
            aria-label="Gender"
            value={gender}
            onChange={(e) => setGender(e.target.value)}
          >
            <option value="">Any gender</option>
            <option value="feminine">Female</option>
            <option value="masculine">Male</option>
            <option value="gender_neutral">Neutral</option>
          </select>
          {filtered && (
            <button type="button" className="btn plain" onClick={clear}>
              Clear
            </button>
          )}
        </div>
      </div>
      {/* biome-ignore lint/a11y/useSemanticElements: these are buttons, not form fields. */}
      <div className="tabline" role="group" aria-label="Show">
        {TABS.map(([name], i) => (
          <button key={name} type="button" aria-pressed={i === tab} onClick={() => setTab(i)}>
            {name}
          </button>
        ))}
      </div>
      {list.error && <Trouble>{say(list.error)}</Trouble>}
      {voices.length > 0 ? (
        <div className="rows">
          {voices.map((v) => (
            <div key={v.id} className={`line ${v.id === chosen ? "on" : ""}`}>
              <Hear voice={v} />
              <button type="button" className="grow" onClick={() => open(v)}>
                <span className="clip">
                  <b>{v.name}</b> <small>{about(v)}</small>
                </span>
                <small className="md:hidden">
                  {[from(v), genderName(v.gender)].filter(Boolean).join(", ")}
                </small>
              </button>
              <span className="side-note">{from(v)}</span>
              <span className="side-note extra">{genderName(v.gender)}</span>
              {v.owner === "library" && <Save voice={v} />}
            </div>
          ))}
        </div>
      ) : list.isPending || list.isPlaceholderData || list.error ? null : filtered ? (
        <Empty
          title="No voices match"
          face={look("night")}
          action={
            <button type="button" className="btn ghost" onClick={clear}>
              Clear filters
            </button>
          }
        >
          Try fewer words, or another language.
        </Empty>
      ) : tab === 1 ? (
        <Empty title="No voices of your own yet" action={empty}>
          Upload or record ten seconds of talking to make one.
        </Empty>
      ) : tab === 2 ? (
        <Empty title="No shared voices yet" face={look("night")}>
          When someone sends you a link to their voice, it appears here.
        </Empty>
      ) : (
        <Empty title="Nothing saved yet" face={look("rose")}>
          Press the heart on a voice to keep it here.
        </Empty>
      )}
      {list.hasNextPage && (
        <button
          type="button"
          className="btn ghost justify-self-center"
          disabled={list.isFetchingNextPage}
          onClick={() => list.fetchNextPage()}
        >
          {list.isFetchingNextPage ? "Loading…" : "Show more"}
        </button>
      )}
    </>
  );
}
