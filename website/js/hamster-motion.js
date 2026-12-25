// How the hamster moves. Nothing here is keyed frame by frame: every part is a
// spring, and the parts have different weights. The eyes arrive first, the head
// follows, and the cheeks and ears swing after it.

import { clamp01, smoothstep } from './math.js';

const STEP = 1 / 240;

class Spring {
  constructor(stiffness, damping, value = 0) {
    this.k = stiffness;
    this.c = damping;
    this.x = value;
    this.v = 0;
    this.to = value;
  }

  step(dt) {
    this.v += (this.k * (this.to - this.x) - this.c * this.v) * dt;
    this.x += this.v * dt;
  }
}

const clamp = (v, limit) => Math.max(-limit, Math.min(limit, v));
const between = (a, b) => a + Math.random() * (b - a);

const BLINK = 0.19;
const NIBBLE = 0.8;

// Eyelids: shut fast, open slower. t runs 0..1 over one blink.
const lid = t => (t < 0.35 ? smoothstep(t / 0.35) : 1 - smoothstep((t - 0.35) / 0.65));

export function createHamsterMotion(still) {
  const eyeX = new Spring(260, 26);
  const eyeY = new Spring(260, 26);
  const headX = new Spring(52, 9.5);
  const headY = new Spring(52, 9.5);
  const roll = new Spring(38, 7);
  const squash = new Spring(210, 13);
  const sink = new Spring(120, 14);
  const cheeks = new Spring(150, 11, 1);
  const swingX = new Spring(95, 8);
  const swingY = new Spring(130, 9);
  const earL = new Spring(240, 12);
  const earR = new Spring(240, 12);
  const springs = [eyeX, eyeY, headX, headY, roll, squash, sink, cheeks, swingX, swingY, earL, earR];

  let time = between(0, 9);
  let glanceIn = 0;
  let glance = [0, 0];
  let blinkIn = between(1, 3);
  let blinkT = 1;
  let nibbleIn = between(2, 4);
  let nibbleT = NIBBLE;
  let twitchIn = between(1.5, 4);

  function idle(dt, watching) {
    time += dt;

    glanceIn -= dt;
    if (glanceIn < 0) {
      glanceIn = between(1.3, 3.4);
      glance = [between(-0.75, 0.75), between(-0.35, 0.45)];
      // A look somewhere else often starts with a blink.
      if (!watching && Math.random() < 0.45) blinkIn = Math.min(blinkIn, 0.02);
    }

    blinkIn -= dt;
    blinkT = Math.min(1, blinkT + dt / BLINK);
    if (blinkIn < 0) {
      blinkT = 0;
      blinkIn = Math.random() < 0.18 ? BLINK + 0.07 : between(2, 5.2);
    }

    nibbleIn -= dt;
    nibbleT += dt;
    if (nibbleIn < 0) {
      nibbleT = 0;
      nibbleIn = between(3.5, 7.5);
    }

    twitchIn -= dt;
    if (twitchIn < 0) {
      twitchIn = between(1.8, 5.5);
      (Math.random() < 0.5 ? earL : earR).v += between(5, 8);
    }
  }

  return {
    // gaze: where to look from here, -1..1 each way, or null to look around.
    // velocity: how fast it is flying, in world units per second.
    update(dt, { gaze, velocity, fill }) {
      cheeks.to = fill;
      if (still) {
        cheeks.x = fill;
        return;
      }
      idle(dt, gaze !== null);
      const [x, y] = gaze || glance;
      eyeX.to = x;
      eyeY.to = y;
      headX.to = x * (gaze ? 0.9 : 0.65);
      headY.to = y * (gaze ? 0.9 : 0.65);
      const vx = clamp(velocity[0], 14);
      const vy = clamp(velocity[1], 14);
      const pace = Math.hypot(vx, vy);
      sink.to = vy * 0.012;

      for (let left = dt; left > 0; left -= STEP) {
        const h = Math.min(STEP, left);
        // Leans into a turn or a flight, and sways a little at rest.
        roll.to = -headX.x * 0.07 - headX.v * 0.018 + Math.sin(time * 0.9) * 0.022
          - vx * 0.030 + Math.sin(time * 7) * Math.min(0.035, pace * 0.006);
        squash.to = Math.sin(time * 2.1) * 0.011 + clamp(Math.abs(vy) * 0.010 - Math.abs(vx) * 0.006, 0.08);
        // The loose parts trail whatever carries them.
        swingX.to = -headX.v * 0.012 - vx * 0.0045;
        swingY.to = headY.v * 0.008 + squash.v * 0.012 - vy * 0.0045;
        earL.to = clamp(headX.v * 0.05 + squash.v * 0.06 + pace * 0.025, 0.42);
        earR.to = clamp(-headX.v * 0.05 + squash.v * 0.06 + pace * 0.025, 0.42);
        for (const spring of springs) spring.step(h);
      }
    },

    // Takes a card in and blows it out again.
    spit() {
      squash.v -= 2.1;
      cheeks.v += 3.4;
      headY.v += 4.5;
      earL.v += 5;
      earR.v += 5;
      blinkIn = Math.min(blinkIn, 0.03);
    },

    // Someone poked it.
    poke() {
      squash.v -= 3;
      cheeks.v += 2.4;
      earL.v += 8;
      earR.v += 8;
      blinkIn = 0;
    },

    pose() {
      const shut = blinkT < 1 ? lid(blinkT) : 0;
      const chewing = nibbleT < NIBBLE ? Math.sin((nibbleT / NIBBLE) * Math.PI) : 0;
      const chew = chewing * Math.sin(nibbleT * 58);
      const stretch = clamp(squash.x, 0.16);
      const size = Math.max(0.3, cheeks.x);
      const cheek = side => ({
        move: [swingX.x, swingY.x + chew * 0.002],
        turn: side * (swingY.x * 1.6 - (size - 1) * 0.10) + swingX.x * 1.3,
        scale: [size * (1 - chew * side * 0.014), size * (1 + chew * side * 0.014)],
      });
      return {
        turnX: headY.x * 0.26,
        turnY: headX.x * 0.44,
        roll: roll.x,
        sink: sink.x,
        // Taller means thinner, so it keeps its volume.
        body: [1 - stretch * 0.7, 1 + stretch],
        parts: {
          earL: { turn: earL.x },
          earR: { turn: -earR.x },
          cheekL: cheek(-1),
          cheekR: cheek(1),
          mouth: { move: [headX.x * 0.006, -headY.x * 0.004 + chew * 0.005] },
          eyes: {
            move: [eyeX.x * 0.017, -eyeY.x * 0.013],
            scale: [1 + shut * 0.10, 1 - shut * 0.88],
          },
        },
      };
    },
  };
}

// How far cards count as being in the mouth on their way through, 0..1.
export const gulp = f => smoothstep(clamp01(1 - Math.abs(f - 0.5) / 0.5));
