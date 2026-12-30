const line = {
  fill: "none",
  stroke: "currentColor",
  strokeLinecap: "round",
  strokeLinejoin: "round",
} as const;

const SHAPES = {
  play: (
    <path
      d="M7 4.6v14.8a1.2 1.2 0 0 0 1.8 1l12-7.4a1.2 1.2 0 0 0 0-2l-12-7.4a1.2 1.2 0 0 0-1.8 1z"
      fill="currentColor"
    />
  ),
  stop: <rect x="5.5" y="5.5" width="13" height="13" rx="3" fill="currentColor" />,
  wait: (
    <path {...line} strokeWidth="3" d="M12 3.5a8.5 8.5 0 1 1-8.5 8.5">
      <animateTransform
        attributeName="transform"
        type="rotate"
        from="0 12 12"
        to="360 12 12"
        dur="0.9s"
        repeatCount="indefinite"
      />
    </path>
  ),
  speak: <path {...line} strokeWidth="2.4" d="M4 10v4M8.5 6v12M13 9v6M17.5 4v16M21.5 10.5v3" />,
  voices: <path {...line} strokeWidth="2.4" d="M9 5h6M6.5 10h11M5 15h14M7 20h10" />,
  clone: (
    <g {...line} strokeWidth="2.2">
      <rect x="8.5" y="3" width="7" height="11" rx="3.5" />
      <path d="M5 11.5a7 7 0 0 0 14 0M12 18.5V21" />
    </g>
  ),
  library: (
    <g {...line} strokeWidth="2.2">
      <rect x="3.5" y="4.5" width="17" height="15" rx="4" />
      <path d="M8 10v4M12 8.5v7M16 10v4" />
    </g>
  ),
  write: <path {...line} strokeWidth="2.2" d="M4 6h16M4 11h16M4 16h9M4 21h5" />,
  plan: (
    <g {...line} strokeWidth="2.2">
      <rect x="3" y="5.5" width="18" height="13.5" rx="3.5" />
      <path d="M3 10.5h18M7 15h3" />
    </g>
  ),
  more: (
    <g fill="currentColor">
      <circle cx="5" cy="12" r="2.2" />
      <circle cx="12" cy="12" r="2.2" />
      <circle cx="19" cy="12" r="2.2" />
    </g>
  ),
  heart: (
    <path
      {...line}
      strokeWidth="2.2"
      d="M12 20.5S3.5 15.6 3.5 9.3A4.7 4.7 0 0 1 12 6.6a4.7 4.7 0 0 1 8.5 2.7c0 6.3-8.5 11.2-8.5 11.2z"
    />
  ),
  send: (
    <path
      d="M3.5 11 20 3.6a.6.6 0 0 1 .8.8L13.4 21a.7.7 0 0 1-1.3-.1l-1.8-6.4-6.6-2.2a.7.7 0 0 1-.2-1.3z"
      fill="currentColor"
    />
  ),
  close: <path {...line} strokeWidth="2.6" d="M6 6l12 12M18 6 6 18" />,
  check: <path {...line} strokeWidth="3" d="m5 12.5 4.5 4.5L19 7.5" />,
  warn: <path {...line} strokeWidth="2.4" d="M12 4 3 19.5h18zM12 10v4M12 17v.01" />,
  search: (
    <path
      {...line}
      strokeWidth="2.2"
      d="M10.5 17a6.5 6.5 0 1 0 0-13 6.5 6.5 0 0 0 0 13zM15.5 15.5 20 20"
    />
  ),
  words: (
    <g {...line} strokeWidth="2.2">
      <path d="M4 5.5A2.5 2.5 0 0 1 6.5 3H20v18H6.5A2.5 2.5 0 0 1 4 18.5z" />
      <path d="M4 18.5A2.5 2.5 0 0 1 6.5 16H20M9 12l3-6 3 6M10 10h4" />
    </g>
  ),
  link: (
    <path
      {...line}
      strokeWidth="2.2"
      d="M10 13.5a4 4 0 0 0 6 .4l3-3a4 4 0 0 0-5.7-5.7l-1.2 1.2M14 10.5a4 4 0 0 0-6-.4l-3 3a4 4 0 0 0 5.7 5.7l1.2-1.2"
    />
  ),
  clock: (
    <g {...line} strokeWidth="2.2">
      <circle cx="12" cy="12" r="8.5" />
      <path d="M12 7.5V12l3 2" />
    </g>
  ),
  key: (
    <g {...line} strokeWidth="2.2">
      <circle cx="8" cy="15.5" r="4" />
      <path d="m11 12.5 8-8M16 7.5l3 3" />
    </g>
  ),
  home: (
    <g {...line} strokeWidth="2.2">
      <rect x="3.5" y="3.5" width="7" height="9" rx="2.2" />
      <rect x="13.5" y="3.5" width="7" height="5" rx="2.2" />
      <rect x="3.5" y="15.5" width="7" height="5" rx="2.2" />
      <rect x="13.5" y="11.5" width="7" height="9" rx="2.2" />
    </g>
  ),
  people: (
    <g {...line} strokeWidth="2.2">
      <circle cx="9" cy="8" r="3.6" />
      <path d="M2.8 19.5a6.3 6.3 0 0 1 12.4 0M16 4.8a3.4 3.4 0 0 1 0 6.4M18 14.4a5.6 5.6 0 0 1 3.4 5.1" />
    </g>
  ),
  team: (
    <path
      {...line}
      strokeWidth="2.2"
      d="M12 3.5 4.5 6.3v5.2c0 4.6 3.1 7.8 7.5 9 4.4-1.2 7.5-4.4 7.5-9V6.3zM9 12l2.2 2.2L15.2 10"
    />
  ),
  inbox: (
    <path
      {...line}
      strokeWidth="2.2"
      d="M3.5 13.5 6 6.3A2 2 0 0 1 7.9 5h8.2A2 2 0 0 1 18 6.3l2.5 7.2V17a2 2 0 0 1-2 2h-13a2 2 0 0 1-2-2zM3.5 13.5h4.7l1.3 2.5h5l1.3-2.5h4.7"
    />
  ),
  ticket: (
    <path
      {...line}
      strokeWidth="2.2"
      d="M3.5 9V7A1.5 1.5 0 0 1 5 5.5h14A1.5 1.5 0 0 1 20.5 7v2a3 3 0 0 0 0 6v2a1.5 1.5 0 0 1-1.5 1.5H5A1.5 1.5 0 0 1 3.5 17v-2a3 3 0 0 0 0-6zM14.5 9.5v5"
    />
  ),
  side: (
    <g {...line} strokeWidth="2.2">
      <rect x="3.5" y="4" width="17" height="16" rx="3" />
      <path d="M9.5 4v16" />
    </g>
  ),
  shade: (
    <g>
      <circle {...line} strokeWidth="2.2" cx="12" cy="12" r="8.5" />
      <path d="M12 3.5a8.5 8.5 0 0 1 0 17z" fill="currentColor" />
    </g>
  ),
  rise: <path {...line} strokeWidth="2.4" d="m3.5 17 6-6 4 4 7-8M15 7h5.5v5.5" />,
  fall: <path {...line} strokeWidth="2.4" d="m3.5 7 6 6 4-4 7 8M15 17h5.5v-5.5" />,
  plus: <path {...line} strokeWidth="2.4" d="M12 5v14M5 12h14" />,
  coins: (
    <g {...line} strokeWidth="2.2">
      <ellipse cx="12" cy="6" rx="7.5" ry="3" />
      <path d="M4.5 6v12c0 1.7 3.4 3 7.5 3s7.5-1.3 7.5-3V6M4.5 12c0 1.7 3.4 3 7.5 3s7.5-1.3 7.5-3" />
    </g>
  ),
  back: <path {...line} strokeWidth="2.4" d="m14.5 6-6 6 6 6" />,
  chart: <path {...line} strokeWidth="2.4" d="M5 20v-6M12 20V4M19 20v-9" />,
  gear: (
    <g {...line} strokeWidth="2.2">
      <path d="M4 7h9M19 7h1M4 17h1M11 17h9" />
      <circle cx="16" cy="7" r="2.6" />
      <circle cx="8" cy="17" r="2.6" />
    </g>
  ),
  out: (
    <path
      {...line}
      strokeWidth="2.2"
      d="M10 4H6.5A2.5 2.5 0 0 0 4 6.5v11A2.5 2.5 0 0 0 6.5 20H10M15 8l4 4-4 4M19 12H9"
    />
  ),
  up: <path {...line} strokeWidth="2.4" d="M12 16V5m0 0L7.5 9.5M12 5l4.5 4.5M5 20h14" />,
  open: <path {...line} strokeWidth="2.4" d="m8 10 4 4 4-4" />,
  updown: <path {...line} strokeWidth="2.4" d="m8 9.5 4-4 4 4M8 14.5l4 4 4-4" />,
  next: <path {...line} strokeWidth="2.4" d="m9.5 6 6 6-6 6" />,
  copy: (
    <g {...line} strokeWidth="2.2">
      <rect x="8.5" y="8.5" width="11.5" height="11.5" rx="3" />
      <path d="M5.5 15.5A2 2 0 0 1 4 13.5v-7A2.5 2.5 0 0 1 6.5 4h7a2 2 0 0 1 2 1.5" />
    </g>
  ),
  down: <path {...line} strokeWidth="2.4" d="M12 4v11m0 0 4.5-4.5M12 15l-4.5-4.5M5 20h14" />,
};
export type IconName = keyof typeof SHAPES;

export const Icon = ({ name }: { name: IconName }) => (
  <svg width="22" height="22" viewBox="0 0 24 24" aria-hidden="true" className="flex-none">
    {SHAPES[name]}
  </svg>
);
