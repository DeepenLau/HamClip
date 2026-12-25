// Keeps the cards off the copy. Each card is projected to screen space, pushed
// sideways while the formations cross over, and shrunk if it still lands on text.
// Shrinking is one-way per frame and recovers slowly, so a card never pops.

import { CAMERA_Z, focalLength, smoothstep } from './math.js';

// How far above and below the card a text box still counts, as a share of the
// viewport height.
const REACH = 0.2;

export function createDodger(count, reducedMotion) {
  // Per-card scale multiplier, 0..1. Owned here, never written from outside.
  const shrink = new Float32Array(count).fill(1);
  // Reused projection result: [left, right, top, bottom, centreX, centreY].
  const box = [0, 0, 0, 0, 0, 0];

  // Projects a card's four corners, in pixels, into box.
  function project(p, q, s, lift, F, W, H) {
    const [x, y, z, w] = q;
    const h = s / 2;
    const ux = (1 - 2 * (y * y + z * z)) * h;
    const uy = 2 * (x * y + w * z) * h;
    const uz = 2 * (x * z - w * y) * h;
    const vx = 2 * (x * y - w * z) * h;
    const vy = (1 - 2 * (x * x + z * z)) * h;
    const vz = 2 * (y * z + w * x) * h;
    const originY = H / 2 - (lift * H) / 2;
    let L = 1e9;
    let R = -1e9;
    let top = 1e9;
    let bottom = -1e9;
    for (let a = -1; a < 2; a += 2) {
      for (let b = -1; b < 2; b += 2) {
        const k = F / Math.max(0.3, CAMERA_Z - p[2] - a * uz - b * vz);
        const X = W / 2 + (p[0] + a * ux + b * vx) * k;
        const Y = originY - (p[1] + a * uy + b * vy) * k;
        if (X < L) L = X;
        if (X > R) R = X;
        if (Y < top) top = Y;
        if (Y > bottom) bottom = Y;
      }
    }
    const k = F / Math.max(0.3, CAMERA_Z - p[2]);
    box[0] = L;
    box[1] = R;
    box[2] = top;
    box[3] = bottom;
    box[4] = W / 2 + p[0] * k;
    box[5] = originY - p[1] * k;
  }

  // card is mutated in place: p[0] may slide, s may shrink.
  // push is 0..1, how much sideways dodging this frame allows.
  function dodge(i, card, lift, push, nearby, dt) {
    const W = innerWidth;
    const H = innerHeight;
    const F = focalLength(H);
    let keep = 1;

    if (nearby.length && card.s > 0.01) {
      project(card.p, card.q, card.s, lift, F, W, H);

      if (push > 0) {
        for (const o of nearby) {
          if (!o.push) continue;
          const top = o.t - scrollY;
          const bottom = o.B - scrollY;
          const gap = Math.max(top - box[3], box[2] - bottom, 0);
          if (gap > H * REACH) continue;
          const weight = smoothstep(1 - gap / (H * REACH)) * push;
          let dx = 0;
          if (o.R < W * 0.74) {
            // Copy on the left: leave to its right.
            const d = o.R - box[0];
            if (d > 0) dx = d * 1.3;
          } else if (o.L > W * 0.26) {
            // Copy on the right: leave to its left.
            const d = box[1] - o.L;
            if (d > 0) dx = -d * 1.3;
          } else {
            // Copy spans the middle: leave by whichever edge is closer.
            const c = box[4] - W / 2;
            const n = Math.max(-1, Math.min(1, c / (W * 0.12)));
            dx = n * Math.max(0, W / 2 + (box[1] - box[0]) * 0.6 - Math.abs(c));
          }
          if (dx) {
            card.p[0] += (dx * weight * (CAMERA_Z - card.p[2])) / F;
            project(card.p, card.q, card.s, lift, F, W, H);
          }
        }
      }

      // Whatever still overlaps decides how far the card has to shrink about its centre.
      const X = box[4];
      const Y = box[5];
      for (const o of nearby) {
        if (o.steerOnly) continue;
        const top = o.t - scrollY;
        const bottom = o.B - scrollY;
        if (box[1] <= o.L || box[0] >= o.R || box[3] <= top || box[2] >= bottom) continue;
        keep = Math.min(
          keep,
          Math.max(
            0,
            (o.L - X) / (box[1] - X),
            (X - o.R) / (X - box[0]),
            (top - Y) / (box[3] - Y),
            (Y - bottom) / (Y - box[2]),
          ),
        );
      }
    }

    shrink[i] = reducedMotion ? keep : Math.min(keep, shrink[i] + dt * 3.5);
    card.s *= shrink[i];
  }

  return { dodge };
}
