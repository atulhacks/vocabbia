import type { SVGProps } from "react";
import { bia, type Look } from "@/lib/looks";

const EMPTY = "#FFE9D9";

/** The drawing shown until 3D Bia is ready, and wherever 3D is not available. */
export function BiaFlat({
  look = bia,
  awake = true,
  filled = 7,
  ...props
}: { look?: Look; awake?: boolean; filled?: number } & SVGProps<SVGSVGElement>) {
  const feet = look.rings[1];
  return (
    <svg viewBox="0 0 200 200" aria-hidden="true" focusable="false" {...props}>
      <ellipse cx="100" cy="184" rx="66" ry="8" fill="#2A1633" opacity=".18" />
      <ellipse cx="80" cy="181" rx="14" ry="8" fill={feet} />
      <ellipse cx="120" cy="181" rx="14" ry="8" fill={feet} />
      {look.radii.map((width, ring) => (
        <rect
          // biome-ignore lint/suspicious/noArrayIndexKey: rings never change order.
          key={ring}
          x={100 - width * 54}
          y={156 - ring * 21}
          width={width * 108}
          height="24"
          rx="12"
          fill={ring < filled ? look.rings[ring] : EMPTY}
        />
      ))}
      <circle cx="100" cy="20" r="7" fill={look.rings[6]} />
      {awake ? (
        [84, 116].map((x) => (
          <g key={x}>
            <ellipse cx={x} cy="86" rx="8" ry="11" fill="#2A1633" />
            <circle cx={x + 3} cy="82" r="3" fill="#fff" />
          </g>
        ))
      ) : (
        <path
          d="M76 88q8 6 16 0M108 88q8 6 16 0"
          stroke="#2A1633"
          strokeWidth="4"
          fill="none"
          strokeLinecap="round"
        />
      )}
    </svg>
  );
}
