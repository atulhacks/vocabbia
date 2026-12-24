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
  down: <path {...line} strokeWidth="2.4" d="M12 4v11m0 0 4.5-4.5M12 15l-4.5-4.5M5 20h14" />,
};
export type IconName = keyof typeof SHAPES;

export const Icon = ({ name }: { name: IconName }) => (
  <svg width="22" height="22" viewBox="0 0 24 24" aria-hidden="true" className="flex-none">
    {SHAPES[name]}
  </svg>
);
