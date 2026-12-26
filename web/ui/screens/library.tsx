"use client";
import { useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";
import { type Job, say, send, useJobs, useVoice } from "@/lib/api";
import { number, spokenWords } from "@/lib/languages";
import { stop } from "@/lib/sound";
import { Choice, SearchBox, useFilters } from "../filters";
import { Icon } from "../icons";
import { Empty, PlayButton, Trouble } from "../parts";
import { useDesk, useReopen, View } from "../studio";

export function Library() {
  const { now, set, clear, any } = useFilters("search", "kind", "source");
  const jobs = useJobs(now);
  const list =
    jobs.data?.pages.flatMap((p) => p.items).filter((j) => j.status !== "cancelled") ?? [];
  const days = Map.groupBy(list, (j) => day(j.created_at));
  return (
    <View title="History">
      <div className="work">
        <div className="col">
          {(any || list.length > 0) && (
            <div className="find">
              <SearchBox
                value={now.search}
                change={(v) => set("search", v)}
                label="Search what was said or heard"
              />
              <div className="filters">
                <Choice
                  label="Kind"
                  value={now.kind}
                  change={(v) => set("kind", v)}
                  options={[
                    ["", "Everything"],
                    ["speech", "Speech"],
                    ["transcription", "Transcripts"],
                  ]}
                />
                <Choice
                  label="Made in"
                  value={now.source}
                  change={(v) => set("source", v)}
                  options={[
                    ["", "Made anywhere"],
                    ["web", "Studio"],
                    ["telegram", "Telegram"],
                    ["api", "API"],
                  ]}
                />
                {any && (
                  <button type="button" className="btn plain" onClick={clear}>
                    Clear
                  </button>
                )}
              </div>
            </div>
          )}
          {jobs.error && <Trouble>{say(jobs.error)}</Trouble>}
          {list.length > 0 ? (
            <div className="rows">
              {[...days].map(([name, items]) => (
                <section key={name} aria-label={name} className="contents">
                  <h2 className="day">{name}</h2>
                  {items.map((j) => (
                    <Item key={j.id} job={j} />
                  ))}
                </section>
              ))}
            </div>
          ) : jobs.isPlaceholderData || !jobs.data ? null : any ? (
            <Empty
              title="Nothing matches"
              action={
                <button type="button" className="btn ghost" onClick={clear}>
                  Clear filters
                </button>
              }
            >
              Try fewer words, or look in another place.
            </Empty>
          ) : (
            <Empty
              title="Nothing here yet"
              action={
                <Link href="/speak" className="btn main">
                  Open Text to speech
                </Link>
              }
            >
              Everything you generate or transcribe is kept here.
            </Empty>
          )}
          {jobs.hasNextPage && (
            <button
              type="button"
              className="btn ghost justify-self-center"
              disabled={jobs.isFetchingNextPage}
              onClick={() => jobs.fetchNextPage()}
            >
              Show older
            </button>
          )}
          {list.length > 0 && (
            <p className="hint">
              Audio is kept for 90 days. Download anything you want to keep longer.
            </p>
          )}
        </div>
      </div>
    </View>
  );
}

const day = (date: string) => {
  const then = new Date(date);
  const days = Math.round(
    (new Date().setHours(0, 0, 0, 0) - new Date(date).setHours(0, 0, 0, 0)) / 864e5,
  );
  if (days < 2) return days === 1 ? "Yesterday" : "Today";
  return then.toLocaleDateString("en-IN", {
    weekday: days < 7 ? "long" : undefined,
    day: "numeric",
    month: "long",
    year: then.getFullYear() === new Date().getFullYear() ? undefined : "numeric",
  });
};
const hour = (date: string) =>
  new Date(date).toLocaleTimeString("en-IN", { hour: "numeric", minute: "2-digit" });
const FROM = { web: "", telegram: ", in Telegram", api: ", through the API" };

function Item({ job }: { job: Job }) {
  const voice = useVoice(job.voice_id).data;
  const { toast } = useDesk();
  const reopen = useReopen();
  const [busy, setBusy] = useState(false);
  const client = useQueryClient();
  const speech = job.kind === "speech";
  const running = job.status === "queued" || job.status === "running";
  const audio = `/api/v1/jobs/${job.id}/audio`;
  const refresh = () => client.invalidateQueries({ queryKey: ["jobs"] });

  const edit = async () => {
    setBusy(true);
    if (!(await reopen(job.id))) setBusy(false);
  };
  const remove = async () => {
    stop();
    setBusy(true);
    try {
      await send("DELETE", `/jobs/${job.id}`);
      await refresh();
      toast("Removed.", async () => {
        try {
          await send("POST", `/jobs/${job.id}/restore`);
          await refresh();
        } catch (error) {
          toast(say(error));
        }
      });
    } catch (error) {
      toast(say(error));
      setBusy(false);
    }
  };

  return (
    <div className="line">
      {speech && job.has_audio ? (
        <PlayButton id={job.id} source={audio} name={job.title} />
      ) : (
        <span className="tap" aria-hidden="true">
          <Icon name={running ? "wait" : speech ? "warn" : "write"} />
        </span>
      )}
      <button type="button" className="grow" disabled={busy} onClick={edit}>
        <span className="sr-only">Open in Text to speech: </span>
        <span className="clip" dir="auto">
          <b>{spokenWords(job.title) || "No words were heard"}</b>
        </span>
        <small>
          {speech ? (voice?.name ?? "Deleted voice") : "Transcript"}, {hour(job.created_at)}
          {FROM[job.source]}
          {running &&
            (job.progress
              ? `. Part ${job.progress.parts_done} of ${job.progress.parts_total}`
              : ". Generating")}
          {job.status === "failed" && ". Failed, and cost nothing"}
          {job.status === "succeeded" && speech && !job.has_audio && ". The audio was not kept"}
        </small>
      </button>
      <span className="side-note text-end">
        {job.credits_used ? `${number(job.credits_used)} credits` : ""}
      </span>
      {job.has_captions && (
        <a
          className="btn plain"
          href={`/api/v1/jobs/${job.id}/captions`}
          download="subtitles.srt"
          aria-label={`Download subtitles for ${job.title}`}
        >
          Subtitles
        </a>
      )}
      {job.has_audio && (
        <a
          className="tap"
          href={audio}
          download={`vocabbia-${job.id.slice(-6)}`}
          aria-label={`Download ${job.title}`}
          title="Download"
        >
          <Icon name="down" />
        </a>
      )}
      <button
        type="button"
        className="tap"
        disabled={busy || running}
        onClick={remove}
        aria-label={`Remove ${job.title}`}
        title="Remove"
      >
        <Icon name="close" />
      </button>
    </div>
  );
}
