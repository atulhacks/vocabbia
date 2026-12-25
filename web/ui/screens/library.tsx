"use client";
import { useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { get, type Job, say, send, useJobs, useVoice } from "@/lib/api";
import { number, spokenWords } from "@/lib/languages";
import { stop } from "@/lib/sound";
import { Icon } from "../icons";
import { Empty, PlayButton, Trouble } from "../parts";
import { useDesk, View } from "../studio";

export function Library() {
  const jobs = useJobs();
  const list =
    jobs.data?.pages.flatMap((p) => p.items).filter((j) => j.status !== "cancelled") ?? [];
  return (
    <View title="History">
      <div className="work">
        <div className="col">
          {jobs.error && <Trouble>{say(jobs.error)}</Trouble>}
          {list.length > 0 ? (
            <div className="rows">
              {list.map((j) => (
                <Item key={j.id} job={j} />
              ))}
            </div>
          ) : (
            jobs.data && (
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
            )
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

const when = (date: string) => {
  const then = new Date(date);
  const days = Math.round(
    (new Date().setHours(0, 0, 0, 0) - new Date(date).setHours(0, 0, 0, 0)) / 864e5,
  );
  const time = then.toLocaleTimeString("en-IN", { hour: "numeric", minute: "2-digit" });
  return days === 0
    ? `Today, ${time}`
    : days === 1
      ? `Yesterday, ${time}`
      : then.toLocaleDateString("en-IN", { day: "numeric", month: "long" });
};

function Item({ job }: { job: Job }) {
  const voice = useVoice(job.voice_id).data;
  const { change, toast } = useDesk();
  const [busy, setBusy] = useState(false);
  const router = useRouter();
  const client = useQueryClient();
  const speech = job.kind === "speech";
  const running = job.status === "queued" || job.status === "running";
  const audio = `/api/v1/jobs/${job.id}/audio`;
  const refresh = () => client.invalidateQueries({ queryKey: ["jobs"] });

  const edit = async () => {
    setBusy(true);
    try {
      const whole = await get<Job>(`/jobs/${job.id}`);
      change({ draft: whole.text ?? "", ...(voice && { voice: voice.id }) });
      router.push("/speak");
    } catch (error) {
      toast(say(error));
      setBusy(false);
    }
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
          {speech ? (voice?.name ?? "Deleted voice") : "Transcript"}, {when(job.created_at)}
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
