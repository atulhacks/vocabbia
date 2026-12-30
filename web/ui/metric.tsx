import Link from "next/link";
import type { ReactNode } from "react";
import { number } from "@/lib/languages";
import { Icon, type IconName } from "./icons";

/** One number worth seeing first, with how it moved. */
export function Metric({
  icon,
  name,
  value,
  move,
  to,
  children,
}: {
  icon: IconName;
  name: string;
  value: ReactNode;
  move?: { now: number; before: number };
  to?: string;
  children?: ReactNode;
}) {
  const share = move?.before ? Math.round(((move.now - move.before) / move.before) * 100) : 0;
  const inside = (
    <>
      <span className="tile">
        <Icon name={icon} />
      </span>
      <span className="what">{name}</span>
      <span className="value">
        <b>{value}</b>
        {share !== 0 && (
          <span className={share > 0 ? "move" : "move down"}>
            <Icon name={share > 0 ? "rise" : "fall"} />
            <span className="sr-only">{share > 0 ? "Up" : "Down"} </span>
            {number(Math.abs(share))}%
          </span>
        )}
      </span>
      {children && <small>{children}</small>}
    </>
  );
  return to ? (
    <Link href={to} className="metric">
      {inside}
    </Link>
  ) : (
    <div className="metric">{inside}</div>
  );
}
