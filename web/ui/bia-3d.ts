import * as T from "three";
import { type Look, bia as usual } from "@/lib/looks";
import { bands as listen } from "@/lib/sound";

/**
 * Bia: seven soft rings on springs, one for each band of sound. There is one of her, and she moves
 * to whichever screen is showing.
 */
export type Mood = "idle" | "listening" | "thinking" | "speaking" | "happy" | "oops";
export interface Stage {
  ground: string;
  near?: number; // how far the camera stands
  aim?: number; // how high it looks
  shift?: number; // moves her sideways, as a part of the width
  from?: number; // the narrowest stage that shift applies to
  asleep?: boolean; // she sleeps until all seven rings are filled
}

type Point = [number, number, number];
interface Pose {
  lean: number;
  nod: number;
  squash: number;
  look: [number, number];
  hands: [Point, Point];
  eye: number;
}
const p = (
  lean: number,
  nod: number,
  squash: number,
  look: [number, number],
  left: Point,
  right: Point,
  eye: number,
): Pose => ({ lean, nod, squash, look, hands: [left, right], eye });
const POSES: Record<Mood | "asleep", Pose> = {
  idle: p(0, 0, 1, [0, 0], [-1.38, 1.02, 0.3], [1.38, 1.02, 0.3], 1),
  listening: p(0.34, 0.14, 1.02, [0.05, 0.02], [-1.36, 0.95, 0.3], [1.2, 1.95, 0.35], 1.12),
  thinking: p(-0.2, -0.05, 1.03, [-0.07, 0.09], [-1.3, 0.85, 0.35], [0.4, 1.24, 1.36], 0.86),
  speaking: p(0, 0, 1.02, [0, 0], [-1.55, 1.3, 0.45], [1.55, 1.3, 0.45], 1),
  happy: p(0, -0.05, 1.06, [0, 0.03], [-1.45, 2.25, 0.2], [1.45, 2.25, 0.2], 1),
  oops: p(0.12, 0.2, 0.8, [0, -0.08], [-1.2, 0.42, 0.6], [1.2, 0.42, 0.6], 0.62),
  asleep: p(0.05, 0.08, 0.95, [0, 0], [-1.28, 0.62, 0.45], [1.28, 0.62, 0.45], 0.07),
};
const INK = "#26102F";
const GHOST = new T.Color("#F6DCCB"); // a ring that has not been filled yet
const FLOOR = 11;
const seven = (value: number) => Array<number>(7).fill(value);

function vinyl(color: string, more: T.MeshPhysicalMaterialParameters = {}) {
  return new T.MeshPhysicalMaterial({
    color,
    roughness: 0.5,
    clearcoat: 0.28,
    clearcoatRoughness: 0.3,
    ...more,
  });
}

/** A flat cylinder with a soft edge. */
function pill(edge: number) {
  const h = 0.196;
  const points = [new T.Vector2(0.0001, -h)];
  for (let i = 0; i <= 16; i++) {
    const a = -Math.PI / 2 + (i / 16) * Math.PI;
    const round = Math.sign(Math.cos(a)) * Math.abs(Math.cos(a)) ** 0.85;
    points.push(new T.Vector2(1 - edge + edge * round, h * Math.sin(a)));
  }
  points.push(new T.Vector2(0.0001, h));
  return new T.LatheGeometry(points, 80);
}

/** One ring of the floor. Sound leaves Bia and travels across them. */
function floorRing(j: number) {
  const inner = j ? 1.7 + (j - 1) * 0.72 : 0;
  const outer = 1.7 + j * 0.72 - 0.04;
  const [h, e] = [1.1, 0.13];
  const points = [j ? new T.Vector2(inner, -h) : new T.Vector2(0.0001, 0)];
  for (let i = 0; j && i <= 6; i++) {
    const a = ((i / 6) * Math.PI) / 2;
    points.push(new T.Vector2(inner + e - e * Math.cos(a), -e + e * Math.sin(a)));
  }
  for (let i = 0; i <= 6; i++) {
    const a = ((i / 6) * Math.PI) / 2;
    points.push(new T.Vector2(outer - e + e * Math.sin(a), -e + e * Math.cos(a)));
  }
  points.push(new T.Vector2(outer, -h));
  const opacity = 1 - T.MathUtils.smoothstep(j, FLOOR * 0.42, FLOOR - 1);
  const mesh = new T.Mesh(
    new T.LatheGeometry(points, 120),
    new T.MeshStandardMaterial({
      roughness: 0.75,
      transparent: opacity < 1,
      opacity,
      side: T.DoubleSide,
    }),
  );
  mesh.receiveShadow = true;
  return mesh;
}

type Ball = T.Mesh<T.SphereGeometry, T.MeshPhysicalMaterial>;

function build() {
  const renderer = new T.WebGLRenderer({
    antialias: true,
    alpha: true,
    powerPreference: "low-power",
  });
  renderer.toneMapping = T.NeutralToneMapping;
  renderer.toneMappingExposure = 1.08;
  renderer.shadowMap.enabled = true;
  renderer.shadowMap.type = T.PCFShadowMap;
  const canvas = renderer.domElement;
  canvas.className = "bia-canvas";
  canvas.setAttribute("aria-hidden", "true");
  const scene = new T.Scene();
  const camera = new T.PerspectiveCamera(26, 1, 0.1, 60);
  const calm = matchMedia("(prefers-reduced-motion: reduce)");

  // A small photo studio lights the vinyl: soft boxes left, right, above and below.
  const room = new T.Scene();
  room.background = new T.Color("#a8937f");
  const box = (at: Point, size: [number, number], color: string, power: number) => {
    const mesh = new T.Mesh(
      new T.PlaneGeometry(...size),
      new T.MeshBasicMaterial({
        color: new T.Color(color).multiplyScalar(power),
        side: T.DoubleSide,
      }),
    );
    mesh.position.set(...at);
    mesh.lookAt(0, 0, 0);
    room.add(mesh);
  };
  box([-5, 4, 4], [4, 5], "#fff6ec", 5);
  box([6, 2, 2], [2.4, 6], "#ffd9e6", 3);
  box([0, 7, -1], [7, 4], "#ffffff", 3);
  box([0, -5, 2], [10, 8], "#ffc59a", 1.3);
  const generator = new T.PMREMGenerator(renderer);
  scene.environment = generator.fromScene(room, 0.035).texture;
  scene.environmentIntensity = 0.6;
  generator.dispose();
  const sun = new T.DirectionalLight("#fff6ea", 2.9);
  sun.position.set(-3.4, 6.4, 5);
  sun.castShadow = true;
  sun.shadow.mapSize.set(1024, 1024);
  sun.shadow.radius = 5;
  sun.shadow.normalBias = 0.035;
  Object.assign(sun.shadow.camera, { left: -4, right: 4, top: 4.5, bottom: -3, near: 1, far: 18 });
  sun.target.position.set(0, 1, 0);
  scene.add(sun, sun.target);

  const body = new T.Group();
  scene.add(body);
  const rings = [0.24, 0.24, 0.24, 0.24, 0.24, 0.31, 0.5].map((edge) => {
    const mesh = new T.Mesh(pill(edge), vinyl("#fff"));
    mesh.castShadow = mesh.receiveShadow = true;
    body.add(mesh);
    return mesh;
  });
  const ball = (radius: number, scale: Point): Ball => {
    const mesh = new T.Mesh(new T.SphereGeometry(radius, 40, 28), vinyl("#fff"));
    mesh.scale.set(...scale);
    mesh.castShadow = true;
    body.add(mesh);
    return mesh;
  };
  const bobble = ball(0.15, [1, 1, 1]);
  const feet = [ball(0.27, [1, 0.55, 1.25]), ball(0.27, [1, 0.55, 1.25])];
  const hands = [ball(0.21, [0.95, 1.08, 0.9]), ball(0.21, [0.95, 1.08, 0.9])];

  const eyes = [-1, 1].map((side) => {
    const eye = new T.Group();
    const open = new T.Group();
    const dark = new T.Mesh(
      new T.SphereGeometry(0.155, 36, 28),
      new T.MeshPhysicalMaterial({
        color: INK,
        roughness: 0.08,
        clearcoat: 1,
        envMapIntensity: 0.7,
      }),
    );
    dark.scale.set(1, 1.32, 0.55);
    const white = new T.MeshBasicMaterial({ color: "#fff", toneMapped: false });
    const big = new T.Mesh(new T.SphereGeometry(0.052, 20, 14), white);
    const small = new T.Mesh(new T.SphereGeometry(0.024, 14, 10), white);
    big.position.set(0.045, 0.085, 0.075);
    small.position.set(-0.05, -0.075, 0.075);
    open.add(dark, big, small);
    const arc = new T.Mesh(
      new T.TorusGeometry(0.13, 0.034, 12, 28, Math.PI),
      new T.MeshStandardMaterial({ color: INK, roughness: 0.3 }),
    );
    eye.add(open, arc);
    body.add(eye);
    return { eye, open, arc, side };
  });
  const cheeks = [-1, 1].map((side) => {
    const mesh = new T.Mesh(
      new T.SphereGeometry(0.15, 28, 18),
      new T.MeshStandardMaterial({
        color: "#FF6F9F",
        roughness: 0.8,
        transparent: true,
        opacity: 0.8,
      }),
    );
    mesh.scale.set(1.15, 0.62, 0.3);
    body.add(mesh);
    return { mesh, side };
  });
  const floor = new T.Group();
  const ground = Array.from({ length: FLOOR }, (_, j) => floorRing(j));
  floor.add(...ground);
  scene.add(floor);

  // What she is asked to be.
  let look = usual;
  let mood: Mood = "idle";
  let fill = 7;
  let stage: HTMLElement | null = null;
  let options: Stage = { ground: usual.ground };

  // Where each part is, and how fast it is moving.
  const size = { at: seven(1), v: seven(0) };
  const sideways = { at: seven(0), v: seven(0) };
  const forward = { at: seven(0), v: seven(0) };
  const radii = [...look.radii];
  const filled = seven(1);
  const squash = { at: 1, v: 0 };
  const handAt: Point[] = POSES.idle.hands.map((h) => [...h]);
  const gaze: [number, number] = [0, 0];
  let eyeOpen = 1;
  let turn = 0;
  let float = 0;
  const heard = new Float32Array(7);
  const past = new Float32Array(160);
  let now = 0;
  let pointer: [number, number] = [0, 0];
  const mix = new T.Color();
  const other = new T.Color();
  const groundColour = new T.Color(usual.ground);
  let seen = false;
  let drawn = false;
  let frameId = 0;
  let last = 0;

  const at = (list: readonly number[], i: number) => list[i] as number;
  const spring = (
    s: { at: number[]; v: number[] },
    i: number,
    goal: number,
    stiff: number,
    damp: number,
    dt: number,
  ) => {
    const v = at(s.v, i) + (-stiff * (at(s.at, i) - goal) - damp * at(s.v, i)) * dt;
    s.v[i] = v;
    s.at[i] = at(s.at, i) + v * dt;
  };

  /** Moves every part one step. still puts them straight where they belong. */
  function pose(t: number, dt: number, still: boolean) {
    const asleep = !!options.asleep && fill < 7;
    const m = POSES[asleep && mood !== "oops" ? "asleep" : mood];
    const k = still ? 1 : 1 - Math.exp(-dt * 9);
    const hop = mood === "happy" && !still ? Math.abs(Math.sin(t * 5)) : 0;
    if (still) heard.fill(0);
    else listen(heard);
    let energy = 0;
    for (const band of heard) energy += band / 7;
    now = (now + 1) % 160;
    past[now] = energy;

    const goal = m.squash + (still ? 0 : Math.sin(t * 1.7) * 0.012) + hop * 0.05;
    if (still) Object.assign(squash, { at: goal, v: 0 });
    else {
      squash.v += (-170 * (squash.at - goal) - 11 * squash.v) * dt;
      squash.at += squash.v * dt;
    }

    let y = 0.32;
    rings.forEach((ring, i) => {
      const u = i / 6;
      const lit = !options.asleep || i < fill ? 1 : 0;
      filled[i] = at(filled, i) + (lit - at(filled, i)) * k;
      radii[i] = at(radii, i) + (at(look.radii, i) - at(radii, i)) * k;
      const sway =
        (still ? 0 : Math.sin(t * 1.1 - i * 0.35) * 0.018 * u) +
        (mood === "thinking" && !still ? Math.sin(t * 2.1 - i * 0.5) * 0.07 * u : 0);
      const x = m.lean * u ** 1.5 * 1.1 + sway;
      const z = m.nod * u ** 1.4 * 1.8;
      if (still) {
        size.at[i] = 1;
        sideways.at[i] = x;
        forward.at[i] = z;
      } else {
        spring(size, i, 1 + (heard[i] as number) * 0.2, 340, 17, dt);
        spring(sideways, i, x, 190 - i * 16, 9, dt);
        spring(forward, i, z, 190 - i * 16, 9, dt);
      }
      const width = at(radii, i) * at(size.at, i) * (1 + (1 - squash.at) * 0.45);
      ring.position.set(at(sideways.at, i), y, at(forward.at, i));
      ring.scale.set(width, Math.max(0.5, squash.at), width);
      ring.rotation.z = -at(sideways.at, i) * 0.12 * u;
      mix.copy(GHOST).lerp(other.set(look.rings[i] as string), at(filled, i));
      ring.material.color.lerp(mix, k);
      y += 0.352 * squash.at;
    });

    const top = (rings[6] as T.Mesh).position;
    float += (0.5 + energy * 0.55 + hop * 0.15 - float) * k;
    bobble.position.set(
      top.x * 1.12,
      top.y + float * (asleep ? 0.68 : 1) + (still ? 0 : Math.sin(t * 2.3) * 0.025),
      top.z * 1.1,
    );
    const tint = (mesh: Ball, colour: string) =>
      mesh.material.color.lerp(asleep ? mix.copy(GHOST) : mix.set(colour), k);
    tint(bobble, look.rings[6] as string);
    feet.forEach((foot, i) => {
      tint(foot, look.rings[1] as string);
      foot.position.set((i ? 1 : -1) * 0.4 * at(radii, 0), 0.13, at(radii, 0) * 0.72);
    });
    hands.forEach((hand, i) => {
      tint(hand, look.rings[0] as string);
      const where = handAt[i] as Point;
      const want = m.hands[i] as Point;
      for (const a of [0, 1, 2] as const) where[a] += (want[a] - where[a]) * (still ? 1 : k * 0.8);
      const wave = mood === "happy" && !still ? Math.sin(t * 11 + i) * 0.12 : 0;
      const talk =
        mood === "speaking" && !still
          ? Math.sin(t * 5 + i * 2) * 0.16 * Math.min(1, energy * 3)
          : 0;
      const drift = still ? 0 : Math.sin(t * 1.7 + i) * 0.02;
      hand.position.set(
        where[0] + wave + at(sideways.at, 3) * 0.7,
        where[1] + talk + drift,
        where[2],
      );
    });

    for (const a of [0, 1] as const)
      gaze[a] += (m.look[a] + (still ? 0 : pointer[a] * 0.05) - gaze[a]) * k;
    const blink = !still && (t % 4.3 < 0.12 || (t % 8.6 > 0.24 && t % 8.6 < 0.34));
    eyeOpen += ((blink ? 0.08 : m.eye) - eyeOpen) * (still ? 1 : Math.min(1, dt * 28));
    const smile = mood === "happy" && !asleep;
    const onRing = (ring: number, angle: number, out: number) => {
      const { x, y: height, z } = (rings[ring] as T.Mesh).position;
      const w = at(radii, ring) * at(size.at, ring) * out;
      return [x + Math.sin(angle) * w, height, z + Math.cos(angle) * w] as const;
    };
    for (const { eye, open, arc, side } of eyes) {
      const angle = side * 0.33 + gaze[0];
      const [x, height, z] = onRing(4, angle, 0.99);
      eye.position.set(x, height - 0.05 + gaze[1], z);
      eye.rotation.y = angle;
      open.visible = !smile && !asleep;
      arc.visible = smile || asleep;
      arc.rotation.z = asleep ? Math.PI : 0;
      arc.position.set(0, asleep ? 0.03 : -0.03, 0.05);
      open.scale.y = Math.max(0.07, eyeOpen);
    }
    for (const { mesh, side } of cheeks) {
      const angle = side * 0.62 + gaze[0] * 0.6;
      const [x, height, z] = onRing(3, angle, 0.99);
      mesh.position.set(x, height + 0.1 + gaze[1] * 0.4, z);
      mesh.rotation.y = angle;
      mesh.visible = !asleep;
    }
    turn += ((still ? -0.14 : pointer[0] * 0.55 - 0.06) - turn) * (still ? 1 : k * 0.6);
    body.rotation.y = turn;
    body.position.y = hop * 0.42;
    ground.forEach((ring, j) => {
      const delay = (mood === "listening" ? FLOOR - j : j) * 5; // Inward while she listens.
      const wave = still ? 0 : (past[(now - delay + 320) % 160] as number);
      ring.position.y = j ? wave * 0.34 * (1 - (j / FLOOR) * 0.6) : 0;
    });
  }

  function paintGround(k: number) {
    groundColour.lerp(mix.set(options.ground), k);
    const hsl = { h: 0, s: 0, l: 0 };
    ground.forEach((ring, j) => {
      groundColour.getHSL(hsl);
      ring.material.color.setHSL(hsl.h, hsl.s, Math.min(0.96, hsl.l * (j % 2 ? 1.045 : 0.965)));
    });
  }

  function frame(ms: number) {
    frameId = 0;
    const t = ms / 1000;
    const dt = Math.min(0.033, Math.max(0.001, t - last));
    last = t;
    const still = calm.matches || !drawn;
    pose(t, dt, still);
    paintGround(still ? 1 : Math.min(1, dt * 6));
    renderer.render(scene, camera);
    stage?.classList.add("is-3d");
    drawn = true;
    if (!calm.matches) next();
  }
  function next() {
    if (!frameId && seen && stage && !document.hidden) frameId = requestAnimationFrame(frame);
  }

  function fit() {
    if (!stage) return;
    const { clientWidth: w, clientHeight: h } = stage;
    if (!w || !h) return;
    renderer.setPixelRatio(Math.min(devicePixelRatio, w * h > 7e5 ? 1.5 : 2));
    renderer.setSize(w, h, false);
    const aside = options.shift && w >= (options.from ?? 900) ? options.shift : 0;
    camera.aspect = w / h;
    const room = aside ? camera.aspect * (options.from ? 0.72 : 0.5) : camera.aspect;
    camera.position.set(0, 2.9, (options.near ?? 9.6) * Math.max(1, 0.92 / room));
    camera.lookAt(0, options.aim ?? 1.42, 0);
    if (aside) camera.setViewOffset(w, h, -w * aside, 0, w, h);
    else camera.clearViewOffset();
    camera.updateProjectionMatrix();
    next();
  }

  const resized = new ResizeObserver(fit);
  const shown = new IntersectionObserver((entries) => {
    seen = entries.at(-1)?.isIntersecting ?? false;
    next();
  });
  addEventListener(
    "pointermove",
    (event) => {
      if (!stage) return;
      const r = stage.getBoundingClientRect();
      const limit = (n: number) => Math.max(-1, Math.min(1, n));
      pointer = [
        limit((event.clientX - r.left - r.width / 2) / 500),
        limit(-(event.clientY - r.top - r.height * 0.45) / 400),
      ];
    },
    { passive: true },
  );
  document.addEventListener("visibilitychange", next);
  calm.addEventListener("change", next);

  const portraits = new Map<string, string>();
  return {
    attach(to: HTMLElement, how: Stage) {
      options = how;
      if (stage !== to) {
        stage?.classList.remove("is-3d");
        resized.disconnect();
        shown.disconnect();
        stage = to;
        to.prepend(canvas);
        groundColour.set(how.ground);
        seen = true;
        drawn = false;
        resized.observe(to);
        shown.observe(to);
      }
      fit();
    },
    detach(from: HTMLElement) {
      if (stage !== from) return; // Another screen already has her.
      from.classList.remove("is-3d");
      resized.disconnect();
      shown.disconnect();
      canvas.remove();
      stage = null;
    },
    be(next3: { look: Look; mood: Mood; fill: number }) {
      const more = next3.fill - fill;
      ({ look, mood, fill } = next3);
      if (more === 1) {
        size.v[fill - 1] = 4.5;
        squash.v -= 1.2;
      }
      next();
    },
    poke() {
      squash.v -= 5.5;
      for (let i = 0; i < 7; i++) sideways.v[i] = (Math.random() - 0.5) * 3 * (i / 6);
      next();
    },
    /** A photograph of a voice, taken once and kept. */
    portrait(of: Look) {
      const kept = portraits.get(of.key);
      if (kept) return kept;
      const before = { look, mood, fill, options };
      look = of;
      mood = "idle";
      fill = 7;
      options = { ground: of.ground };
      floor.visible = false;
      renderer.setPixelRatio(1);
      renderer.setSize(360, 360, false);
      camera.clearViewOffset();
      camera.aspect = 1;
      camera.position.set(0, 2.5, 9.2);
      camera.lookAt(0, 1.52, 0);
      camera.updateProjectionMatrix();
      pose(0, 0.016, true);
      renderer.render(scene, camera);
      const image = canvas.toDataURL("image/webp", 0.9);
      portraits.set(of.key, image);
      floor.visible = true;
      ({ look, mood, fill, options } = before);
      drawn = false; // Everything goes back to its place on the next frame.
      fit();
      return image;
    },
  };
}

export type Bia = ReturnType<typeof build>;
let only: Bia | undefined;
export function theBia(): Bia {
  only ??= build();
  return only;
}
