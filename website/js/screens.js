// One entry per <section>, in document order. Each entry owns the card formation
// for its screen and how much of the viewport its copy may take.
//
// formation(i, scene) places card i and returns:
//   p    [x, y, z] in world units
//   q    orientation quaternion
//   s    edge length in world units
//   sh   1 when the card casts the hero sheen, 0 otherwise
//   dim  0..1, how far the card fades towards the background
//
// hamster(scene) is where the hamster settles once it has led the cards in:
//   p       [x, y, z] of its centre in world units
//   s       width of the icon square it is drawn in
//   cheeks  1 as in the icon, less when they are emptier
//
// scene is a per-frame snapshot from main.js:
//   count, time, mobile, halfWidth, scaleFit, viewportHeight,
//   tiltX / tiltY   smoothed pointer, -1..1
//   queue           eased index of the next card in the paste queue
//   lock            0 unlocked .. 1 locked
//   match           per-card 0..1, how well it matches the active search filter
//   wallX           world x where the search wall may start, right of the copy

import { gulp } from './hamster-motion.js';
import {
  CAMERA_Z,
  pixelsPerUnit,
  quatMultiply,
  quatNlerp,
  quatRotate,
  quatX,
  quatY,
  quatZ,
  smoothstep,
} from './math.js';

// Rotates a formation-local point into world space, then offsets it.
function tilt(p, q, group, offset, scale = 1) {
  const rotated = quatRotate(group, p.map(v => v * scale));
  return { p: rotated.map((v, i) => v + offset[i]), q: quatMultiply(group, q), s: scale };
}

// The hero and download screens thread their cards along a square knot: four
// straight runs joined by three-quarter turns, each quarter rotated 90 degrees.
const KNOT_HALF = 1.18;
const KNOT_RADIUS = 0.98;
const KNOT_RUN = 2 * KNOT_HALF;
const KNOT_ARC = 1.5 * Math.PI * KNOT_RADIUS;
const KNOT_LENGTH = 4 * (KNOT_RUN + KNOT_ARC);

// Returns [x, y, z, angle] at arc length s along the knot.
function knot(s) {
  s = ((s % KNOT_LENGTH) + KNOT_LENGTH) % KNOT_LENGTH;
  const quarter = Math.floor(s / (KNOT_RUN + KNOT_ARC));
  const u = s - quarter * (KNOT_RUN + KNOT_ARC);
  let x, y, z, angle;
  if (u < KNOT_RUN) {
    x = -KNOT_HALF + u;
    y = KNOT_HALF;
    angle = 0;
    z = 0.5 - u / KNOT_RUN;
  } else {
    const f = (u - KNOT_RUN) / KNOT_ARC;
    const t = f * 1.5 * Math.PI;
    x = KNOT_HALF + KNOT_RADIUS * Math.sin(t);
    y = KNOT_HALF + KNOT_RADIUS - KNOT_RADIUS * Math.cos(t);
    angle = t;
    z = -0.5 + f;
  }
  const r = (-quarter * Math.PI) / 2;
  const c = Math.cos(r);
  const n = Math.sin(r);
  return [x * c - y * n, x * n + y * c, z * 0.95, angle + r];
}

// The paste screen lines its cards up in one row. The search bar above them and
// the two copy blocks around them are placed from the same three numbers, so
// they are exported for layout.js.
export function pasteCardWidth(mobile, viewportHeight) {
  return mobile ? 1.72 : 1.86 * Math.min(1, Math.max(0.82, viewportHeight / 860));
}

const pasteCardY = mobile => (mobile ? -0.05 : -0.26);

// Gap in pixels between the top of the card row and the bottom of the bar.
const BAR_GAP = 58;

// The bar sits at 50svh + this, in pixels, i.e. just above the card row.
export function pasteBarOffset(mobile, viewportHeight) {
  const ppu = pixelsPerUnit(viewportHeight);
  return -(pasteCardY(mobile) * ppu + (pasteCardWidth(mobile, viewportHeight) * ppu) / 2 + BAR_GAP);
}

export const SCREENS = [
  {
    id: 'hero',
    room: { desktop: 0.80, mobile: 0.40 },
    // A slow knot of cards drifting past the headline.
    formation(i, s) {
      const [x, y, z, angle] = knot((i / s.count) * KNOT_LENGTH + s.time * 0.55);
      const q = quatMultiply(quatZ(angle), quatY(-0.30));
      const group = quatMultiply(
        quatX(-0.30 + s.tiltY * 0.18),
        quatMultiply(quatY(-0.34 + s.tiltX * 0.28), quatZ(0.05)),
      );
      const offset = s.mobile ? [0, 1.45, 0] : [s.halfWidth * 0.50, 0.15, 0];
      const r = tilt([x, y, z], q, group, offset, s.mobile ? 0.48 : 0.86 * s.scaleFit);
      return { ...r, s: r.s * 0.98, sh: 1 };
    },
    // At the middle of the knot, clear in front of every card there.
    hamster: s => ({
      p: s.mobile ? [0, 1.36, 1.2] : [s.halfWidth * 0.455, 0.14, 1.9],
      s: s.mobile ? 1.36 : 2.38 * s.scaleFit,
      cheeks: 1,
    }),
  },
  {
    id: 'paste',
    room: null,
    textRoom(pin, copyIndex, { mobile, viewportHeight: H }) {
      const by = pasteBarOffset(mobile, H);
      const style = getComputedStyle(pin);
      const cardPx = pasteCardWidth(mobile, H) * pixelsPerUnit(H);
      if (copyIndex === 0) return H / 2 + by - parseFloat(style.paddingTop) - 14;
      if (H / 2 + by <= 0) return 0;
      return H - (H / 2 + by + BAR_GAP + cardPx) - parseFloat(style.paddingBottom) - 18;
    },
    // One flat row under the panel mock-up, centred on the screen.
    formation(i, s) {
      const w = pasteCardWidth(s.mobile, s.viewportHeight);
      const j = ((i + s.count / 2) % s.count) - s.count / 2;
      const x = (j - (s.mobile ? 0 : 2.2)) * w * 1.05;
      return {
        p: [x + (s.mobile ? -0.4 : -0.1), pasteCardY(s.mobile), 0],
        q: [0, 0, 0, 1],
        s: w,
        sh: 0,
      };
    },
    // Leans on the top edge of the row, like a driver on the box.
    hamster: s => ({
      p: s.mobile
        ? [1.12, 1.72, 0.3]
        : [s.halfWidth * 0.66, pasteCardY(false) + pasteCardWidth(false, s.viewportHeight) / 2 + 0.52, 0.3],
      s: s.mobile ? 1.0 : 2.2 * s.scaleFit,
      cheeks: 1,
    }),
  },
  {
    id: 'layout',
    room: { desktop: 0.78, mobile: 0.44 },
    // A calm upper-right arc of cards that subtly fans horizontally or stacks
    // tighter when the visitor toggles the layout preview below.
    formation(i, s) {
      const v = s.layoutVertical ?? 1;
      const band = i % 16;
      const tier = Math.floor(i / 16);
      const u = (band - 7.5) / 7.5;
      const spreadX = (s.mobile ? 1.35 : 2.35 * s.scaleFit) * (1 - v * 0.42);
      const spreadY = (s.mobile ? 0.22 : 0.38) * (0.45 + v * 0.55);
      const x = u * spreadX + Math.sin(s.time * 0.6 + i * 0.4) * 0.08;
      const y = -Math.abs(u) * spreadY + (tier - 2.5) * 0.14;
      const z = -1.6 - tier * 0.55 - Math.abs(u) * 0.4;
      const group = quatMultiply(
        quatX(-0.22 + s.tiltY * 0.08),
        quatY((-0.24 + v * 0.36) + s.tiltX * 0.16),
      );
      const offset = s.mobile
        ? [-0.55, 2.26, -1.6]
        : [s.halfWidth * 0.28, 2.15, -1.2];
      const r = tilt([x, y, z], quatZ(u * (v ? -0.18 : 0.08)), group, offset, s.mobile ? 0.38 : 0.58 * s.scaleFit);
      return { ...r, s: r.s * 0.78, sh: 0, dim: 0.28 + tier * 0.08 };
    },
    // Perches in the open cream sky above the desktop layout stage.
    hamster: s => ({
      p: s.mobile ? [0.92, 2.24, 0.6] : [s.halfWidth * 0.56, 2.02, 0.7],
      s: s.mobile ? 0.88 : 1.66 * s.scaleFit,
      cheeks: 1,
    }),
  },
  {
    id: 'queue',
    room: { desktop: 0.60, mobile: 0.44 },
    // A fan of queued cards. Everything before scene.queue has already been
    // pasted, so it flies back to the grid it came from.
    formation(i, s) {
      const j = i - s.queue;
      if (j < 0) {
        const f = Math.min(1, -j);
        const step = s.mobile ? 0.55 : 1.02 * s.scaleFit;
        const x = (s.mobile ? -1.36 : -s.halfWidth * 0.84) + (i % 4) * step;
        const y = (s.mobile ? 0.88 : -1.35) - Math.floor(i / 4) * step;
        const from = [s.mobile ? -0.4 : -s.halfWidth * 0.36, s.mobile ? 2.12 : 1.30, 2.4];
        const size = s.mobile ? 0.50 : 0.92 * s.scaleFit;
        const facing = quatMultiply(quatY(-0.75), quatX(-0.10));
        // Into the mouth, then out to its place in the grid.
        const mouth = s.mobile ? [1.12, 0.36, 1.15] : [-s.halfWidth * 0.09, -1.16, 1.15];
        const eating = f < 0.5;
        const g = eating ? (f * 2) ** 2 : 1 - (2 - f * 2) ** 3;
        const [a, b] = eating ? [from, mouth] : [mouth, [x, y, 0]];
        const p = a.map((v, k) => v + (b[k] - v) * g);
        p[1] += Math.sin(g * Math.PI) * (eating ? 0.25 : 0.12);
        return {
          p,
          q: eating ? quatNlerp(facing, [0, 0, 0, 1], g) : quatZ((1 - g) * 1.6),
          s: eating ? (s.mobile ? 1.3 : 1.82 * s.scaleFit) * (1 - g * 0.94) : size * (0.1 + 0.9 * g),
          sh: 0,
        };
      }
      return {
        p: [
          (s.mobile ? -0.45 : -s.halfWidth * 0.38) + j * (s.mobile ? 0.20 : 0.34 * s.scaleFit),
          (s.mobile ? 2.07 : 1.30) + j * (s.mobile ? 0.10 : 0.11),
          1.9 - j * 0.62,
        ],
        q: quatMultiply(quatY(-0.75 + s.tiltX * 0.08), quatX(-0.10 + s.tiltY * 0.05)),
        s: s.mobile ? 1.3 : 1.82 * s.scaleFit,
        sh: 0,
      };
    },
    // Beside the pasted cards. Its cheeks empty as the queue is pasted.
    hamster: s => ({
      p: s.mobile ? [1.12, 0.56, 0.6] : [-s.halfWidth * 0.09, -0.95, 0.6],
      s: s.mobile ? 1.12 : 2.3 * s.scaleFit,
      cheeks: 1.06 - 0.075 * Math.floor(s.queue + 0.5) + 0.10 * gulp(s.queue % 1),
    }),
  },
  {
    id: 'find',
    room: { desktop: 0.80, mobile: 0.40 },
    // A wall of cards. Matches of the active filter lift and brighten; the wall
    // shrinks to nothing where it would reach the copy or the screen edge.
    formation(i, s) {
      const cols = s.mobile ? 8 : 12;
      const rows = s.count / cols;
      const x = (i % cols) - (cols - 1) / 2;
      const y = (rows - 1) / 2 - Math.floor(i / cols);
      const h = s.match[i];
      const group = quatMultiply(quatX(-0.62 + s.tiltY * 0.08), quatZ(0.42 + s.tiltX * 0.04));
      const offset = s.mobile ? [0, 1.65, -3.5] : [s.halfWidth * 0.42, 0.95, -2.5];
      const r = tilt(
        [x * 1.04, y * 1.04, h * 1.12],
        [0, 0, 0, 1],
        group,
        offset,
        s.mobile ? 1 : 0.96 * s.scaleFit,
      );
      const k = CAMERA_Z / (CAMERA_Z - r.p[2]);
      const X = r.p[0] * k;
      const Y = r.p[1] * k;
      const clip = s.mobile
        ? Math.min((Y + 0.25) / 0.12, (3.0 - Y) / 0.12)
        : Math.min((X - s.wallX) / 0.14, (2.75 - Y) / 0.12);
      return {
        ...r,
        s: (1 + h * 0.12) * Math.max(0, Math.min(1, clip)),
        sh: 0,
        dim: (1 - h) * 0.66,
      };
    },
    // Over the copy, watching the wall.
    hamster: s => ({
      p: s.mobile ? [1.1, -0.12, 0.6] : [-s.halfWidth * 0.56, 1.35, 0.6],
      s: s.mobile ? 0.86 : 2.3 * s.scaleFit,
      cheeks: 1,
    }),
  },
  {
    id: 'lock',
    room: { desktop: 0.80, mobile: 0.44 },
    // A Fibonacci sphere of cards that turns its back when the vault locks.
    formation(i, s) {
      const y = 1 - ((i + 0.5) / s.count) * 2;
      const ring = Math.sqrt(1 - y * y);
      const angle = i * 2.39996 + s.time * 0.12;
      const radius = 2.36 - s.lock * 0.46;
      const n = [Math.cos(angle) * ring, y, Math.sin(angle) * ring];
      const outward = quatMultiply(quatY(Math.atan2(n[0], n[2])), quatX(-Math.asin(y)));
      const facing = quatMultiply(outward, quatY(s.lock * Math.PI));
      const group = quatMultiply(quatX(0.25 + s.tiltY * 0.16), quatY(s.tiltX * 0.42));
      const offset = s.mobile ? [0, 1.45, -1.2] : [-s.halfWidth * 0.50, 0.10, 0];
      const t = tilt(n.map(v => v * radius), facing, group, offset, s.mobile ? 0.58 : 0.88 * s.scaleFit);
      return { ...t, s: t.s * (0.86 - s.lock * 0.02), sh: 0 };
    },
    // Inside the sphere, which closes around it.
    hamster: s => ({
      p: s.mobile ? [0, 1.45, -1.2] : [-s.halfWidth * 0.50, 0.10, 0],
      s: s.mobile ? 0.9 : 1.9 * s.scaleFit,
      cheeks: 1,
    }),
  },
  {
    id: 'priv',
    room: { desktop: 0.80, mobile: 0.62 },
    // A single stack seen from above: the whole history sitting on one machine.
    formation(i, s) {
      const col = i % 4;
      const layer = Math.floor(i / 4);
      const y = -1.9 + layer * 0.17;
      const group = quatMultiply(quatX(0.50 + s.tiltY * 0.08), quatY(-0.62 + s.time * 0.10 + s.tiltX * 0.32));
      const offset = s.mobile ? [0, 2.62, -1.6] : [s.halfWidth * 0.58, 0.18, -0.9];
      const t = tilt(
        [(col % 2 - 0.5) * 1.66, y, (col >> 1) * 1.66 - 0.83],
        quatMultiply(quatY((layer % 5 - 2) * 0.012), quatX(-Math.PI / 2)),
        group,
        offset,
        s.mobile ? 0.4 : 0.90 * s.scaleFit,
      );
      return { ...t, s: t.s * 1.60, sh: 0 };
    },
    // Looks out over the top of the stack; beside it on a phone.
    hamster: s => ({
      p: s.mobile ? [1.2, 1.9, 0] : [s.halfWidth * 0.58, 2.74, -1.0],
      s: s.mobile ? 0.86 : 1.7 * s.scaleFit,
      cheeks: 1.06,
    }),
  },
  {
    id: 'keys',
    room: { desktop: 0.45, mobile: 0.62 },
    // A keyboard-flat field with a wave running across it, like keys pressed in turn.
    formation(i, s) {
      const cols = 16;
      const x = (i % cols) - 7.5;
      const z = 2.5 - Math.floor(i / cols);
      const press = Math.pow(Math.max(0, Math.sin(s.time * 1.5 - x * 0.62 - z * 1.3)), 22);
      const scale = s.mobile ? 0.62 : 0.92 * s.scaleFit;
      const t = tilt(
        [x * 1.14 + (Math.floor(i / cols) % 2) * 0.3, z * 1.14, -press * 0.34],
        [0, 0, 0, 1],
        quatX(-0.92 + s.tiltY * 0.08),
        s.mobile ? [0, 2.75, -1] : [0, 2.48, -1.2],
        scale,
      );
      return { ...t, s: t.s * 1.04, sh: 0 };
    },
    // Below the field of keys, right of the heading.
    hamster: s => ({
      p: s.mobile ? [1.12, 0.98, 0.6] : [s.halfWidth * 0.62, -0.12, 0.6],
      s: s.mobile ? 0.86 : 2.0 * s.scaleFit,
      cheeks: 1,
    }),
  },
  {
    id: 'pricing',
    room: { desktop: 0.80, mobile: 0.68 },
    // A calm ring of cards parked to the right of the pricing plans on desktop,
    // or floating high above the plans on mobile.
    formation(i, s) {
      const ring = i % 24;
      const layer = Math.floor(i / 24);
      const a = (ring / 24) * Math.PI * 2 + s.time * 0.14 + layer * 0.28;
      const radius = (s.mobile ? 0.96 : 1.54 * s.scaleFit) + layer * 0.15;
      const x = Math.cos(a) * radius;
      const y = Math.sin(a) * radius * (s.mobile ? 0.40 : 0.72);
      const z = -0.9 - layer * 0.48 + Math.sin(a * 2) * 0.16;
      const group = quatMultiply(
        quatX(0.32 + s.tiltY * 0.10),
        quatY(-0.34 + s.tiltX * 0.22),
      );
      const offset = s.mobile
        ? [0, 2.58, -1.6]
        : [s.halfWidth * 0.63, 0.18, -0.8];
      const r = tilt([x, y, z], quatZ(a - Math.PI / 2), group, offset, s.mobile ? 0.34 : 0.58 * s.scaleFit);
      return { ...r, s: r.s * 0.80, sh: layer === 0 ? 0.5 : 0, dim: 0.18 + layer * 0.10 };
    },
    // Inside the ring on desktop; tucked high on the right on mobile.
    hamster: s => ({
      p: s.mobile ? [1.14, 2.16, 0.5] : [s.halfWidth * 0.63, 0.20, 1.4],
      s: s.mobile ? 0.80 : 1.90 * s.scaleFit,
      cheeks: 1.04,
    }),
  },
  {
    id: 'get',
    room: { desktop: 0.80, mobile: 0.52 },
    // The hero knot again, turned to face the other way.
    formation(i, s) {
      const [x, y, z, angle] = knot((i / s.count) * KNOT_LENGTH + s.time * 0.55);
      const q = quatMultiply(quatZ(angle), quatY(-0.30));
      const group = quatMultiply(
        quatX(-0.50 + s.tiltY * 0.16),
        quatMultiply(quatY(0.46 + s.tiltX * 0.26), quatZ(0.785)),
      );
      const offset = s.mobile ? [0, 2.10, -1] : [s.halfWidth * 0.55, 0.16, -0.4];
      const r = tilt([x, y, z], q, group, offset, s.mobile ? 0.42 : 0.86 * s.scaleFit);
      return { ...r, s: r.s * 0.98, sh: 1 };
    },
    // The middle of the knot again, with everything stowed.
    hamster: s => ({
      p: s.mobile ? [0, 1.92, 0.6] : [s.halfWidth * 0.50, 0.15, 1.9],
      s: s.mobile ? 1.1 : 2.24 * s.scaleFit,
      cheeks: 1.08,
    }),
  },
];

export const screenIndex = id => SCREENS.findIndex(s => s.id === id);
