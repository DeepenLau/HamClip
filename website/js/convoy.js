// The flight from one screen to the next. The hamster goes first along a curve;
// the cards leave their formation one by one, fall in behind it on the same
// curve, and peel off to their new places.

import { CAMERA_Z, HALF_FOV, clamp01, quatMultiply, quatNlerp, quatY, quatZ, smoothstep } from './math.js';

// Shares of the handover: how long one flight takes, and how far the first card
// is behind the hamster. The last card lands exactly as the handover ends.
const FLIGHT = 0.56;
const HEADWAY = 0.065;

export const leaderTime = blend => clamp01(blend / FLIGHT);
export const cardTime = (blend, order) =>
  clamp01((blend - HEADWAY - order * (1 - FLIGHT - HEADWAY)) / FLIGHT);

const lerp = (a, b, t) => a + (b - a) * t;
const HALF_HEIGHT = CAMERA_Z * Math.tan(HALF_FOV);

// from and to are where the hamster sits on either screen. The curve swings
// wide and towards the camera, and arrives from above.
export function createRoute(from, to, liftFrom, liftTo, mobile) {
  const wide = mobile ? 0.7 : 2.1;
  const near = mobile ? 0.8 : 1.5;
  const side = to[0] >= from[0] ? 1 : -1;
  const a = [from[0] + side * wide * 0.5, from[1] + (mobile ? 0.5 : 1.0), Math.max(from[2], 0) + near];
  const b = [to[0] - side * wide, to[1] + (mobile ? 0.6 : 1.3), Math.max(to[2], 0) + near];

  // Position on the curve, 0..1 along it. lift is in half viewport heights.
  function at(s) {
    const r = 1 - s;
    const p = from.map((v, k) => r * r * r * v + 3 * r * r * s * a[k] + 3 * r * s * s * b[k] + s * s * s * to[k]);
    p[0] += Math.sin(s * Math.PI * 2) * wide * 0.45 * side;
    return { p, lift: lerp(liftFrom, liftTo, s) };
  }

  // Direction of travel as seen on screen, in world units per unit of s.
  function heading(s) {
    const u = at(Math.max(0, s - 0.02));
    const v = at(Math.min(1, s + 0.02));
    const span = Math.min(1, s + 0.02) - Math.max(0, s - 0.02);
    return [(v.p[0] - u.p[0]) / span, (v.p[1] - u.p[1] + (v.lift - u.lift) * HALF_HEIGHT) / span];
  }

  return { at, heading };
}

// How far behind the hamster's face the nearest following card may come.
const CLEARANCE = 0.95;

// Places card i, t of the way through its own flight. leaderZ is the hamster's
// depth right now: no card on the curve passes in front of it.
export function fly(i, t, from, to, route, time, scale, leaderZ) {
  const s = smoothstep(t);
  const { p, lift } = route.at(s);
  const joined = smoothstep(clamp01(t / 0.34));
  const leaving = smoothstep(clamp01((t - 0.64) / 0.36));

  // A loose string of cards, rippling as it goes.
  const [hx, hy] = route.heading(s);
  const length = Math.hypot(hx, hy) || 1;
  const ripple = Math.sin(time * 4 - t * 16) * 0.20 + Math.sin(i * 2.4) * 0.26;
  const track = [
    p[0] - (hy / length) * ripple * scale,
    p[1] + (hx / length) * ripple * scale,
    Math.min(p[2] - 0.5, leaderZ - CLEARANCE) + Math.cos(i * 2.4) * 0.3 * scale,
  ];
  // Upright enough to read: the card banks with the turn but never flips over.
  const bank = Math.atan2(hy, Math.abs(hx) + 0.6 * length) * (hx < 0 ? -1 : 1) * 0.7;
  const facing = quatMultiply(quatZ(bank + Math.sin(time * 5 + i) * 0.05), quatY(hx < 0 ? 0.45 : -0.45));

  return {
    p: track.map((v, k) => lerp(lerp(from.p[k], v, joined), to.p[k], leaving)),
    q: quatNlerp(quatNlerp(from.q, facing, joined), to.q, leaving),
    s: lerp(lerp(from.s, 0.92 * scale, joined), to.s, leaving),
    sh: lerp(from.sh, to.sh, s),
    dim: lerp(lerp(from.dim || 0, 0, joined), to.dim || 0, leaving),
    lift,
  };
}
