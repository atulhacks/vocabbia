import type { Voice } from "./api";

/** How a voice is drawn: seven ring colours and widths, low notes first, and the ground it stands on. */
export interface Look {
  key: string;
  rings: readonly string[];
  radii: readonly number[];
  ground: string;
}

const T = "#FF7A1A";
const M = "#FFC22E";
const B = "#FF9CC4";
const R = "#D4246A";
const P = "#6A3182";
const A = "#2FB5AC";
const C = "#FFE4D0";
const S = "#6DB4FF";

const COLOURS: Record<string, { name: string; ground: string; rings: string[] }> = {
  tangerine: { name: "Tangerine", ground: "#FFB8D4", rings: [T, M, T, "#FF8F36", T, R, M] },
  mango: { name: "Mango", ground: "#BFE3FF", rings: [M, A, M, A, M, A, M] },
  berry: { name: "Berry", ground: "#FFC9A3", rings: [R, T, M, R, T, M, R] },
  ocean: { name: "Ocean", ground: "#FFB8D4", rings: [S, S, C, S, S, C, S] },
  night: { name: "Night", ground: "#BFE3FF", rings: [P, P, P, T, T, P, M] },
  rose: { name: "Rose", ground: "#FFD36B", rings: [R, B, R, B, R, B, C] },
  lagoon: { name: "Lagoon", ground: "#FFC9A3", rings: [A, C, A, C, A, C, R] },
  sunset: { name: "Sunset", ground: "#BDEBE4", rings: [M, M, T, T, R, R, P] },
  candy: { name: "Candy", ground: "#E3CCF5", rings: [B, C, B, C, B, C, B] },
  forest: { name: "Forest", ground: "#FFD36B", rings: [A, A, P, A, A, P, M] },
  cherry: { name: "Cherry", ground: "#BDEBE4", rings: [C, R, C, R, C, R, C] },
  circus: { name: "Circus", ground: "#E3CCF5", rings: [T, P, T, P, T, P, T] },
};
export const choices = Object.entries(COLOURS).map(([id, c]) => ({ id, name: c.name }));

// Low voices are wide at the base, high voices are slim.
const SHAPES = {
  wide: [1.28, 1.27, 1.21, 1.13, 1.01, 0.85, 0.58],
  slim: [0.86, 1.01, 1.12, 1.13, 1.02, 0.82, 0.5],
  round: [0.94, 1.13, 1.2, 1.15, 1.02, 0.78, 0.47],
};
type Shape = keyof typeof SHAPES;

const made = new Map<string, Look>(); // The same look is always the same object, so React can compare it.
export function look(colours: string, shape: Shape = "round"): Look {
  const id = COLOURS[colours] ? colours : "tangerine";
  const key = `${id}-${shape}`;
  const before = made.get(key);
  if (before) return before;
  const { ground, rings } = COLOURS[id] as (typeof COLOURS)[string];
  const fresh = { key, ground, rings, radii: SHAPES[shape] };
  made.set(key, fresh);
  return fresh;
}

export const bia = look("tangerine");

/** A voice keeps the look its owner chose. Library voices always get the same one from their id. */
export function lookOf(voice: Pick<Voice, "id" | "gender" | "look">): Look {
  const shape: Shape =
    voice.gender === "masculine" ? "wide" : voice.gender === "feminine" ? "slim" : "round";
  if (voice.look) return look(voice.look, shape);
  let sum = 7;
  for (const letter of voice.id) sum = (sum * 31 + letter.charCodeAt(0)) % 9973;
  return look(choices[sum % choices.length]?.id ?? "tangerine", shape);
}
