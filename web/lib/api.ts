"use client";
import { QueryClient, useInfiniteQuery, useQuery } from "@tanstack/react-query";

export interface Voice {
  id: string;
  name: string;
  tagline?: string;
  description: string;
  language: string;
  gender?: string;
  owner: "library" | "mine" | "shared";
  country?: string;
  accents: { id: string; locale: string; native: boolean }[];
  favourite: boolean;
  look?: string;
}
export interface Job {
  id: string;
  kind: "speech" | "transcription";
  source: "web" | "telegram" | "api";
  status: "queued" | "running" | "succeeded" | "failed" | "cancelled";
  title: string;
  text?: string;
  voice_id?: string;
  progress?: { parts_done: number; parts_total: number };
  credits_used?: number;
  has_audio: boolean;
  has_captions: boolean;
  error?: string;
  created_at: string;
}
export interface Me {
  plan: null | {
    id: string;
    name: string;
    api: boolean;
    monthly_credits: number;
    max_voices: number;
    max_characters_per_job: number;
    period_ends_at: string;
  };
  credits: { available: number; held: number };
  since: string;
  totals: { clips: number; characters: number; transcribed_seconds: number; voices: number };
}
export interface Page<T> {
  items: T[];
  next_cursor?: string;
}

/** A problem the API explained in words meant for people. */
export class Problem extends Error {
  constructor(
    message: string,
    public code: string,
  ) {
    super(message);
  }
}

const OFFLINE = "Vocabbia can’t be reached. Check your connection and try again.";

export async function ask(path: string, init?: RequestInit): Promise<Response> {
  let answer: Response;
  try {
    answer = await fetch(path, init);
  } catch (cause) {
    if (cause instanceof DOMException && cause.name === "AbortError") throw cause;
    throw new Problem(OFFLINE, "offline");
  }
  if (answer.ok) return answer;
  const said = await answer.json().catch(() => null);
  const code = said?.error?.code ?? "internal_error";
  if (code === "signed_out") location.assign("/sign-in");
  if (code === "no_active_plan") location.assign("/unlock"); // It ended while they were here.
  throw new Problem(
    said?.error?.message ?? "Something went wrong on our side. Please try again.",
    code,
  );
}

export const get = async <T>(path: string): Promise<T> => (await ask(`/api/v1${path}`)).json();
export const send = (method: string, path: string, body?: unknown) =>
  ask(`/api/v1${path}`, {
    method,
    ...(body instanceof FormData
      ? { body }
      : body !== undefined && {
          body: JSON.stringify(body),
          headers: { "Content-Type": "application/json" },
        }),
  });

export const say = (error: unknown) =>
  error instanceof Problem ? error.message : "Something went wrong. Please try again.";

export const makeClient = () =>
  new QueryClient({
    defaultOptions: {
      queries: {
        staleTime: 30_000,
        retry: (count, error) =>
          count < 2 &&
          !(error instanceof Problem && !["offline", "internal_error"].includes(error.code)),
      },
    },
  });

export const useMe = () => useQuery({ queryKey: ["me"], queryFn: () => get<Me>("/me") });

export const useVoice = (id?: string) =>
  useQuery({
    queryKey: ["voice", id],
    queryFn: () => get<Voice>(`/voices/${id}`),
    enabled: !!id,
    staleTime: 600_000,
  });

export interface VoiceQuery {
  search?: string;
  language?: string;
  gender?: string;
  owner?: "" | "library" | "mine" | "shared";
  accent?: string;
  favourites?: boolean;
  limit?: number;
}
export const voicesPath = (q: VoiceQuery, cursor = "") => {
  const query = new URLSearchParams();
  for (const [name, value] of Object.entries({ ...q, cursor }))
    if (value) query.set(name, String(value));
  return `/voices?${query}`;
};
export const useVoices = (q: VoiceQuery, on = true) =>
  useInfiniteQuery({
    enabled: on,
    queryKey: ["voices", q],
    queryFn: ({ pageParam }) => get<Page<Voice>>(voicesPath(q, pageParam)),
    initialPageParam: "",
    getNextPageParam: (page) => page.next_cursor || undefined,
    placeholderData: (previous) => previous,
  });

export interface Accent {
  id: string;
  name: string;
  language: string;
  locale: string;
}
/** Accents that someone's own voice can learn. */
export const useAccents = () =>
  useQuery({
    queryKey: ["accents"],
    queryFn: async () => (await get<Page<Accent>>("/accents")).items,
    staleTime: Number.POSITIVE_INFINITY,
  });

export interface Word {
  text: string;
  say: string;
}
export const useWords = () =>
  useQuery({ queryKey: ["words"], queryFn: async () => (await get<Page<Word>>("/words")).items });

export interface JobQuery {
  search?: string;
  kind?: string;
  source?: string;
  limit?: number;
}
export const useJobs = (q: JobQuery = {}, on = true) =>
  useInfiniteQuery({
    queryKey: ["jobs", q],
    enabled: on,
    queryFn: ({ pageParam }) => {
      const query = new URLSearchParams();
      for (const [name, value] of Object.entries({ limit: 20, ...q, cursor: pageParam }))
        if (value) query.set(name, String(value));
      return get<Page<Job>>(`/jobs?${query}`);
    },
    initialPageParam: "",
    getNextPageParam: (page) => page.next_cursor || undefined,
    placeholderData: (previous) => previous,
    // Long scripts keep going while someone waits here.
    refetchInterval: (query) =>
      query.state.data?.pages[0]?.items.some((j) => j.status === "queued" || j.status === "running")
        ? 2_000
        : false,
  });
