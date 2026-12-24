"use client";
import { useEffect, useRef, useState } from "react";
import { bia, type Look } from "@/lib/looks";
import type { Bia, Mood, Stage } from "./bia-3d";
import { BiaFlat } from "./bia-flat";

let loading: Promise<Bia | null> | undefined;
/** 3D is fetched after the page works. Without it, she stays a drawing. */
const load = () => {
  loading ??= import("./bia-3d")
    .then((m) => m.theBia())
    .catch((problem) => {
      console.warn("3D is not available, so Bia stays a drawing.", problem);
      return null;
    });
  return loading;
};

export function BiaStage({
  look = bia,
  mood = "idle",
  fill = 7,
  className = "",
  ...how
}: { look?: Look; mood?: Mood; fill?: number; className?: string } & Partial<Stage>) {
  const place = useRef<HTMLDivElement>(null);
  const [she, setShe] = useState<Bia | null>(null);
  const { ground = look.ground, near, aim, shift, from, asleep } = how;

  useEffect(() => {
    const element = place.current;
    let here = true;
    let got: Bia | null = null;
    load().then((b) => {
      if (!here) return;
      got = b;
      setShe(b);
    });
    return () => {
      here = false;
      if (element) got?.detach(element);
    };
  }, []);
  useEffect(() => she?.be({ look, mood, fill }), [she, look, mood, fill]);
  useEffect(() => {
    if (place.current) she?.attach(place.current, { ground, near, aim, shift, from, asleep });
  }, [she, ground, near, aim, shift, from, asleep]);

  return (
    <div
      ref={place}
      className={`stage ${className}`}
      aria-hidden="true"
      onPointerDown={() => she?.poke()}
    >
      <BiaFlat className="still" look={look} awake={!asleep || fill === 7} filled={fill} />
    </div>
  );
}

/** A small picture of a voice. */
export function Portrait({ look, className }: { look: Look; className?: string }) {
  const [image, setImage] = useState<string>();
  useEffect(() => {
    let here = true;
    load().then((b) => {
      if (b && here) setImage(b.portrait(look));
    });
    return () => {
      here = false;
    };
  }, [look]);
  return image ? (
    // biome-ignore lint/performance/noImgElement: it was just drawn in this browser.
    <img className={className} src={image} alt="" width={360} height={360} />
  ) : (
    <BiaFlat className={className} look={look} />
  );
}
