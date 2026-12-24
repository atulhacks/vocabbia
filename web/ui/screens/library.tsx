"use client";
import { useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { get, type Job, say, send, useJobs, useVoice } from "@/lib/api";
import { bia, lookOf } from "@/lib/looks";
import { stop } from "@/lib/sound";
import { Portrait } from "../bia";
import { Icon } from "../icons";
import { Empty, PlayButton, Trouble } from "../parts";
import { useDesk } from "../studio";

export function Library() {
  const jobs = useJobs();
  const list =
    jobs.data?.pages.flatMap((p) => p.items).filter((j) => j.status !== "cancelled") ?? [];
  return (
    <div className="page">
      <h1>Library</h1>
      {jobs.error && <Trouble>{say(jobs.error)}</Trouble>}
      {list.length > 0 ? (
        <div>
          {list.map((j) => (
            <Item key={j.id} job={j} />
          ))}
        </div>
      ) : (
        jobs.data && (
          <Empty
            title="Things you make appear here"
            action={
              <Link href="/speak" className="btn main">
                Make something
              </Link>
            }
          >
            Speak your first line and it will be waiting for you.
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
          Show older things
        </button>
      )}
      {list.length > 0 && (
        <p className="hint">Sound is kept for 90 days. Save anything you want to keep longer.</p>
      )}
    </div>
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
    <div className="item">
      {speech && job.has_audio ? (
        <PlayButton small id={job.id} source={audio} name={job.title} />
      ) : (
        <span className="round sm soft" aria-hidden="true">
          <Icon name={running ? "wait" : speech ? "warn" : "write"} />
        </span>
      )}
      <Portrait look={voice ? lookOf(voice) : bia} className="face" />
      <div className="min-w-0">
        <button type="button" className="again" disabled={busy} onClick={edit}>
          <span className="sr-only">Use again: </span>
          <span className="clip" dir="auto">
            {job.title || "Nothing was heard"}
          </span>
        </button>
        <small>
          {speech ? (voice?.name ?? "A deleted voice") : "Written down"}, {when(job.created_at)}
          {running &&
            (job.progress
              ? `. Made ${job.progress.parts_done} of ${job.progress.parts_total} parts`
              : ". Being made")}
          {job.status === "failed" && ". Didn’t work, and cost nothing"}
          {job.status === "succeeded" && speech && !job.has_audio && ". The sound was not kept"}
        </small>
      </div>
      <div className="acts">
        {job.has_audio && (
          <a
            className="round sm soft"
            href={audio}
            download={`vocabbia-${job.id.slice(-6)}.mp3`}
            aria-label={`Save ${job.title}`}
          >
            <Icon name="down" />
          </a>
        )}
        <button
          type="button"
          className="round sm soft"
          disabled={busy || running}
          onClick={remove}
          aria-label={`Remove ${job.title}`}
        >
          <Icon name="close" />
        </button>
      </div>
    </div>
  );
}
