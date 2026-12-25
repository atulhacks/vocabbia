"use client";
import { useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useEffect, useRef, useState } from "react";
import { ask, say, send, useMe, useVoices, useWords, type Word } from "@/lib/api";
import { count } from "@/lib/languages";
import { play, unlock, useSound } from "@/lib/sound";
import { Icon } from "../icons";
import { Empty, Trouble } from "../parts";
import { useDesk, View, WithPlan } from "../studio";

export const Words = () => (
  <WithPlan>
    <List />
  </WithPlan>
);

function List() {
  const { data: words, error } = useWords();
  const [editing, setEditing] = useState<Word | "new">();
  const { data: me } = useMe();
  const client = useQueryClient();
  const { toast, voice } = useDesk();
  const own = useVoices({ limit: 1 }).data?.pages[0]?.items[0]?.id;
  const [busy, setBusy] = useState("");
  const sound = useSound();
  const add = (
    <button type="button" className="btn main" onClick={() => setEditing("new")}>
      Add a word
    </button>
  );
  const hear = async (word: Word) => {
    const speaker = voice ?? own;
    if (!speaker) return;
    unlock();
    setBusy(word.text);
    try {
      const answer = await ask("/api/v1/speech", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ voice_id: speaker, text: word.text }),
      });
      await play(`word ${word.text}`, await answer.blob());
      void client.invalidateQueries({ queryKey: ["me"] });
    } catch (error) {
      toast(say(error));
    }
    setBusy("");
  };
  const remove = async (word: Word) => {
    const put = async (method: string) => {
      await (method === "DELETE"
        ? send("DELETE", `/words?text=${encodeURIComponent(word.text)}`)
        : send("PUT", "/words", { words: [word] }));
      await client.invalidateQueries({ queryKey: ["words"] });
    };
    try {
      await put("DELETE");
      toast(`${word.text} is said the ordinary way again.`, () => {
        put("PUT").catch((error) => toast(say(error)));
      });
    } catch (error) {
      toast(say(error));
    }
  };
  return (
    <View title="Pronunciation" actions={words?.length ? add : undefined}>
      <div className="work">
        <div className="col">
          <p className="lead">
            Teach your voices how to say names and brands. It works everywhere: here, in Telegram
            and through the API.
          </p>
          {error && <Trouble>{say(error)}</Trouble>}
          {words?.length ? (
            <div className="rows">
              {words.map((w) => (
                <div key={w.text} className="line">
                  <button
                    type="button"
                    className="round sm"
                    disabled={!!busy || (me?.credits.available ?? 0) < count(w.text)}
                    aria-label={`Hear ${w.text}, for ${count(w.text)} credits`}
                    onClick={() => void hear(w)}
                  >
                    <Icon
                      name={
                        busy === w.text ? "wait" : sound.id === `word ${w.text}` ? "stop" : "play"
                      }
                    />
                  </button>
                  <button type="button" className="grow" onClick={() => setEditing(w)}>
                    <span className="sr-only">Change </span>
                    <span className="clip" dir="auto">
                      <b>{w.text}</b>
                    </span>
                    <small className="clip">Sounds like {w.say}</small>
                  </button>
                  <button
                    type="button"
                    className="tap"
                    aria-label={`Remove ${w.text}`}
                    title="Remove"
                    onClick={() => void remove(w)}
                  >
                    <Icon name="close" />
                  </button>
                </div>
              ))}
            </div>
          ) : (
            words && (
              <Empty title="No words yet" action={add}>
                When a voice says a name wrong, add it here once and it is right from then on.
              </Empty>
            )
          )}
          {!!words?.length && (
            <p className="hint">
              Hearing a word uses one credit for each letter. There is room for 200 words.
            </p>
          )}
        </div>
      </div>
      {editing && (
        <Edit word={editing === "new" ? undefined : editing} close={() => setEditing(undefined)} />
      )}
    </View>
  );
}

function Edit({ word, close }: { word?: Word; close: () => void }) {
  const box = useRef<HTMLDialogElement>(null);
  const [text, setText] = useState(word?.text ?? "");
  const [sounds, setSounds] = useState(word?.say ?? "");
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const client = useQueryClient();
  const { toast } = useDesk();
  useEffect(() => box.current?.showModal(), []);
  const save = async (event: FormEvent) => {
    event.preventDefault();
    setBusy(true);
    setProblem("");
    try {
      await send("PUT", "/words", { words: [{ text: text.trim(), say: sounds.trim() }] });
      await client.invalidateQueries({ queryKey: ["words"] });
      toast("Saved.");
      box.current?.close();
    } catch (error) {
      setProblem(say(error));
      setBusy(false);
    }
  };
  return (
    <dialog ref={box} className="window" aria-labelledby="word-title" onClose={close}>
      <form onSubmit={save}>
        <h2 id="word-title">{word ? "Change a word" : "Add a word"}</h2>
        <label className="knob">
          <span className="label">Word or name</span>
          <input
            className="field"
            value={text}
            maxLength={60}
            required
            readOnly={!!word}
            placeholder="Nguyen"
            onChange={(e) => setText(e.target.value)}
          />
        </label>
        <label className="knob">
          <span className="label">Sounds like</span>
          <input
            className="field"
            value={sounds}
            maxLength={120}
            required
            placeholder="win"
            onChange={(e) => setSounds(e.target.value)}
          />
        </label>
        <p className="hint">
          Write it the way it sounds, with the loud part in capitals: vo-KAB-ia. Capitals in the
          word itself don’t matter.
        </p>
        <Trouble>{problem}</Trouble>
        <div className="row justify-end">
          <button type="button" className="btn ghost" onClick={() => box.current?.close()}>
            Cancel
          </button>
          <button
            type="submit"
            className="btn main"
            disabled={busy || !text.trim() || !sounds.trim()}
          >
            Save word
          </button>
        </div>
      </form>
    </dialog>
  );
}
