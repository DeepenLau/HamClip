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
// scene is a per-frame snapshot from main.js:
//   count, time, mobile, halfWidth, scaleFit, viewportHeight,
//   tiltX / tiltY   smoothed pointer, -1..1
//   queue           eased index of the next card in the paste queue
//   lock            0 unlocked .. 1 locked
//   match           per-card 0..1, how well it matches the active search filter
//   wallX           world x where the search wall may start, right of the copy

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
        const e = smoothstep(f);
        const step = s.mobile ? 0.74 : 1.02 * s.scaleFit;
        const x = (s.mobile ? -1.3 : -s.halfWidth * 0.84) + (i % 4) * step;
        const y = (s.mobile ? 0.75 : -1.35) - Math.floor(i / 4) * step;
        const from = [s.mobile ? -0.4 : -s.halfWidth * 0.36, s.mobile ? 1.8 : 1.30, 2.4];
        return {
          p: [
            from[0] + (x - from[0]) * e,
            from[1] + (y - from[1]) * e,
            2.4 * (1 - e) + Math.sin(f * 3.14) * 1.1,
          ],
          q: quatNlerp(quatMultiply(quatY(-0.75), quatX(-0.10)), [0, 0, 0, 1], e),
          s: (s.mobile ? 0.68 : 0.92 * s.scaleFit) + (1 - e) * 0.95 * s.scaleFit,
          sh: 0,
        };
      }
      return {
        p: [
          (s.mobile ? -0.45 : -s.halfWidth * 0.38) + j * (s.mobile ? 0.20 : 0.34 * s.scaleFit),
          (s.mobile ? 1.75 : 1.30) + j * (s.mobile ? 0.10 : 0.11),
          1.9 - j * 0.62,
        ],
        q: quatMultiply(quatY(-0.75 + s.tiltX * 0.08), quatX(-0.10 + s.tiltY * 0.05)),
        s: s.mobile ? 1.3 : 1.82 * s.scaleFit,
        sh: 0,
      };
    },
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
      const offset = s.mobile ? [0, 2.62, -1.6] : [s.halfWidth * 0.58, 0.38, -0.9];
      const t = tilt(
        [(col % 2 - 0.5) * 1.66, y, (col >> 1) * 1.66 - 0.83],
        quatMultiply(quatY((layer % 5 - 2) * 0.012), quatX(-Math.PI / 2)),
        group,
        offset,
        s.mobile ? 0.4 : 0.90 * s.scaleFit,
      );
      return { ...t, s: t.s * 1.60, sh: 0 };
    },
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
  },
];

export const screenIndex = id => SCREENS.findIndex(s => s.id === id);
