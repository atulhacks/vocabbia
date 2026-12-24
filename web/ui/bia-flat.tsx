import type { SVGProps } from "react";

/** Seven ring colours and seven ring widths, bottom to top. Every voice has its own. */
export interface BiaLook {
  rings: readonly string[];
  radii: readonly number[];
}

export const biaLook: BiaLook = {
  rings: ["#FF7A1A", "#FFC22E", "#FF7A1A", "#FF8F36", "#FF7A1A", "#D4246A", "#FFC22E"],
  radii: [0.94, 1.13, 1.2, 1.15, 1.02, 0.78, 0.47],
};

const EMPTY = "#FFE9D9";

/** The drawing shown until 3D Bia is ready, and wherever 3D is not available. */
export function BiaFlat({
  look = biaLook,
  awake = true,
  filled = 7,
  ...props
}: { look?: BiaLook; awake?: boolean; filled?: number } & SVGProps<SVGSVGElement>) {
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
