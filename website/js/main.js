// Wires the page together: owns the interaction state, runs the frame loop, and
// hands finished instance data to the renderer.

import { buildAtlas, kindForInstance, loadImages, tileForInstance } from './cards.js';
import { SITE_CONFIG } from './config.js';
import { FILTERS, SHORTCUTS, UI_TEXT } from './content.js';
import { cardTime, createRoute, fly, leaderTime } from './convoy.js';
import { createDodger } from './dodge.js';
import { createHamsterMotion } from './hamster-motion.js';
import { EXTENT, buildSheet } from './hamster.js';
import { initLayoutDemo } from './layout-demo.js';
import * as layout from './layout.js';
import {
  CAMERA_Z,
  clamp01,
  focalLength,
  quatMultiply,
  quatRotate,
  quatX,
  quatY,
  quatZ,
  smoothstep,
} from './math.js';
import { FLOATS_PER_CARD, createRenderer } from './renderer.js';
import { SCREENS } from './screens.js';
import { checkoutUrl, onSale } from './sale.js';
import { initTheme, isDark } from './theme.js';

export const CARD_COUNT = 96;
export { FLOATS_PER_CARD, quatRotate };

// How long a lost GPU context may take to come back before the page stops waiting.
const CONTEXT_WAIT_MS = 3000;

const reducedMotion = matchMedia('(prefers-reduced-motion:reduce)').matches;
const root = document.documentElement;
const renderer = createRenderer(document.getElementById('gl'));
const dodger = createDodger(CARD_COUNT, reducedMotion);
const leaderDodger = createDodger(1, reducedMotion);

export const instances = new Float32Array(CARD_COUNT * FLOATS_PER_CARD);
export const hasScene = renderer !== null;

initTheme();

// Scene state. Every value here is written from this file and nowhere else.
let time = 0;
let pointerX = 0;
let pointerY = 0;
let tiltX = 0;
let tiltY = 0;
let queueTarget = 3;
let queueEased = 3;
let layoutVerticalTarget = 1;
let layoutVerticalEased = 1;
let lockTarget = 0;
let lockEased = 0;
let activeFilter = FILTERS[0][0];
let screenProgress = 0;
let lastFrame = 0;
let darkAmount = isDark() ? 1 : 0;
let intro = reducedMotion ? 1 : 0;
const match = new Float32Array(CARD_COUNT);
let hamsters = [];

// Each section paints its own ground, from its --bg. The scene draws them, since
// the canvas lies behind the copy.
const sections = [...document.querySelectorAll('section')];
const nav = document.querySelector('nav');
const readGround = section => {
  const hex = getComputedStyle(section).getPropertyValue('--bg').trim();
  return [1, 3, 5].map(i => parseInt(hex.slice(i, i + 2), 16) / 255);
};
const grounds = sections.map(readGround);
let groundTargets = sections.map(readGround);
new MutationObserver(() => (groundTargets = sections.map(readGround)))
  .observe(root, { attributeFilter: ['data-theme'] });

const sectionAt = y => {
  let i = sections.length - 1;
  while (i > 0 && layout.sectionTops[i] > y) i--;
  return i;
};

// The nav takes the colours of whichever section is behind it.
function syncNav() {
  const { tone } = sections[sectionAt(scrollY + 36)].dataset;
  if (nav.dataset.tone !== tone) nav.dataset.tone = tone;
}

const motion = createHamsterMotion(reducedMotion);
// How long the hamster keeps watching a pointer that has stopped.
const WATCH_MS = 2600;
let pointerMoved = -Infinity;
let lastSpot = null;

const currentScreen = () => Math.min(SCREENS.length - 2, Math.floor(screenProgress));

// Moves the hamster to its place on the route and returns what the renderer needs.
// s is how far along it is, and seat the mix of the two places it sits in.
function leadHamster(route, s, seat, nearby, dt) {
  const { p, lift } = route.at(s);
  const body = { p, q: [0, 0, 0, 1], s: seat.s * 0.9 };
  leaderDodger.dodge(0, body, lift, Math.min(1, s * (1 - s) * 9), nearby, dt);

  const k = focalLength(innerHeight) / (CAMERA_Z - p[2]);
  const x = innerWidth / 2 + p[0] * k;
  const y = innerHeight / 2 - p[1] * k - (lift * innerHeight) / 2;
  const flying = clamp01(s * (1 - s) * 12);
  // Only the flight counts as speed, not the page carrying it along at rest.
  const velocity = lastSpot && dt > 0
    ? [((x - lastSpot[0]) / k / dt) * flying, (-(y - lastSpot[1]) / k / dt) * flying]
    : [0, 0];
  lastSpot = [x, y];

  const toward = (from, to, reach) => Math.max(-1, Math.min(1, (to - from) / reach));
  let gaze = null;
  if (Math.hypot(...velocity) > 1.2) {
    // Eyes on the road.
    gaze = [toward(0, velocity[0], 6), toward(0, -velocity[1], 8)];
  } else if (performance.now() - pointerMoved < WATCH_MS) {
    gaze = [
      toward(x, ((pointerX + 1) / 2) * innerWidth, innerWidth * 0.36),
      toward(y, ((pointerY + 1) / 2) * innerHeight, innerHeight * 0.45),
    ];
  }
  motion.update(dt, { gaze, velocity, fill: seat.cheeks });
  const m = motion.pose();
  return {
    p: [p[0], p[1] - m.sink * flying, p[2]],
    s: body.s / 0.9,
    q: quatMultiply(quatZ(m.roll), quatMultiply(quatY(m.turnY), quatX(m.turnX))),
    body: m.body,
    parts: m.parts,
    lift,
  };
}

const mixSeats = (a, b, t) => ({ s: a.s + (b.s - a.s) * t, cheeks: a.cheeks + (b.cheeks - a.cheeks) * t });

// Refreshed each frame and passed to the formations, so they stay pure functions.
const scene = {
  count: CARD_COUNT,
  match,
  time: 0,
  mobile: false,
  halfWidth: 0,
  scaleFit: 1,
  viewportHeight: 0,
  tiltX: 0,
  tiltY: 0,
  queue: queueTarget,
  layoutVertical: layoutVerticalTarget,
  lock: 0,
  wallX: 0,
};

if (!renderer) {
  // No WebGL2: no scene, so hide the canvas and keep the page a plain document.
  root.classList.add('nogl');
  layout.setFlatOnly(true);
} else {
  renderer.allocate(instances.byteLength);
}

function refit() {
  renderer?.resize(innerWidth, innerHeight);
  layout.measureViewport();
  layout.fitText();
  layout.measureObstacles();
}

// The browser can take the GPU context away at any time: a driver reset, sleep,
// too many tabs. Hide the dead canvas at once, since it would paint a blank page.
// If no new context arrives, use the same flat page as without WebGL2.
let contextTimer = 0;
let cardImages = null;

function setFlat(on) {
  layout.keepingPlace(() => {
    layout.setFlatOnly(on);
    refit();
  });
}

renderer?.watchContext(
  () => {
    root.classList.add('nogl');
    contextTimer = setTimeout(setFlat, CONTEXT_WAIT_MS, true);
  },
  () => {
    clearTimeout(contextTimer);
    renderer.setup();
    renderer.allocate(instances.byteLength);
    setFlat(false);
    if (cardImages) uploadAtlas();
    root.classList.remove('nogl');
  },
);

function uploadAtlas() {
  const size = renderer.atlasTileSize();
  renderer.setAtlas(buildAtlas(cardImages, size));
  renderer.setHamster(buildSheet(size));
}

addEventListener('resize', refit);
document.fonts.ready.then(refit);
refit();

function frame(t) {
  requestAnimationFrame(frame);
  t /= 1000;
  const dt = Math.min(0.05, t - lastFrame || 0.016);
  lastFrame = t;

  if (!reducedMotion) time += dt;
  tiltX += (pointerX - tiltX) * 0.06;
  tiltY += (pointerY - tiltY) * 0.06;

  const target = layout.progress();
  screenProgress = reducedMotion ? target : screenProgress + (target - screenProgress) * (1 - Math.exp(-dt * 9));
  const queueBefore = queueEased;
  if (reducedMotion) queueEased = queueTarget;
  else if (queueTarget < queueEased) queueEased += (queueTarget - queueEased) * (1 - Math.exp(-dt * 7));
  else queueEased = Math.min(queueTarget, queueEased + dt * Math.max(1.5, (queueTarget - queueEased) * 2.4));
  // Halfway through a card's trip it is in the hamster's mouth.
  if (Math.floor(queueEased + 0.5) > Math.floor(queueBefore + 0.5)) motion.spit();
  layoutVerticalEased = reducedMotion
    ? layoutVerticalTarget
    : layoutVerticalEased + (layoutVerticalTarget - layoutVerticalEased) * (1 - Math.exp(-dt * 6));
  lockEased = reducedMotion ? lockTarget : lockEased + (lockTarget - lockEased) * (1 - Math.exp(-dt * 4.5));
  const darkTarget = isDark() ? 1 : 0;
  darkAmount = reducedMotion ? darkTarget : darkAmount + (darkTarget - darkAmount) * (1 - Math.exp(-dt * 7.5));
  intro = Math.min(1, intro + dt / 2.6);

  grounds.forEach((ground, i) => ground.forEach((v, c) => {
    ground[c] = reducedMotion ? groundTargets[i][c] : v + (groundTargets[i][c] - v) * (1 - Math.exp(-dt * 7.5));
  }));

  layout.updateNavMask();
  syncNav();

  const H = innerHeight;
  const current = currentScreen();
  const blend = screenProgress - current;
  const near = boxes => layout.metrics.flat
    ? []
    : boxes.filter(o => o.B - scrollY > -H * 0.25 && o.t - scrollY < H * 1.25);
  const nearby = near(layout.obstacles);
  // Each screen's formation rides up with its own section as it scrolls past.
  const liftAt = j => Math.max(-2.4, Math.min(2.4, ((scrollY - layout.sectionTops[j]) * 2) / H));
  const liftA = liftAt(current);
  const liftB = liftAt(current + 1);

  scene.time = time;
  scene.mobile = layout.metrics.mobile;
  scene.halfWidth = layout.metrics.halfWidth;
  scene.scaleFit = layout.metrics.scaleFit;
  scene.wallX = layout.metrics.wallX;
  scene.viewportHeight = H;
  scene.tiltX = tiltX;
  scene.tiltY = tiltY;
  scene.queue = queueEased;
  scene.layoutVertical = layoutVerticalEased;
  scene.lock = lockEased;

  const seatA = SCREENS[current].hamster(scene);
  const seatB = SCREENS[current + 1].hamster(scene);
  // On load the convoy flies in from the distance.
  const arriving = intro < 1 && screenProgress < 0.02;
  const gate = { p: [scene.halfWidth * 0.1, 3.4, -20], q: [0, 0, 0, 1], s: 0, sh: 0 };
  const route = arriving
    ? createRoute(gate.p, seatA.p, liftA, liftA, scene.mobile)
    : createRoute(seatA.p, seatB.p, liftA, liftB, scene.mobile);
  const stage = arriving ? intro : blend;
  const s = smoothstep(leaderTime(stage));
  const leaderZ = route.at(s).p[2];
  const cardScale = scene.mobile ? 0.52 : scene.scaleFit;

  for (let i = 0; i < CARD_COUNT; i++) {
    match[i] += ((!activeFilter || kindForInstance(i) === activeFilter ? 1 : 0) - match[i]) * 0.14;
    const t = cardTime(stage, i / (CARD_COUNT - 1));
    let card;
    if (arriving) card = fly(i, t, gate, SCREENS[0].formation(i, scene), route, time, cardScale, leaderZ);
    else if (t <= 0) card = { ...SCREENS[current].formation(i, scene), lift: liftA };
    else if (t >= 1) card = { ...SCREENS[current + 1].formation(i, scene), lift: liftB };
    else {
      card = fly(i, t, SCREENS[current].formation(i, scene), SCREENS[current + 1].formation(i, scene), route, time, cardScale, leaderZ);
    }
    dodger.dodge(i, card, card.lift, Math.min(1, t * (1 - t) * 9), nearby, dt);
    instances.set(
      [...card.p, card.s, ...card.q, tileForInstance(i), card.dim || 0, card.sh || 0, card.lift],
      i * FLOATS_PER_CARD,
    );
  }

  if (reducedMotion) {
    // No flight: it simply sits on each screen.
    hamsters = [leadHamster(route, 0, seatA, [], dt), leadHamster(route, 1, seatB, [], dt)];
  } else {
    const seat = arriving ? { ...seatA, s: seatA.s * Math.min(1, 0.3 + s) } : mixSeats(seatA, seatB, s);
    hamsters = [leadHamster(route, s, seat, near(layout.textBoxes), dt)];
  }
  const top = sectionAt(scrollY);
  const below = Math.min(top + 1, sections.length - 1);
  renderer.draw(instances, {
    aspect: layout.metrics.aspect,
    grounds: [grounds[top], grounds[below]],
    split: below > top ? layout.sectionTops[below] - scrollY : H,
    dark: darkAmount,
    hamsters,
  });
}

// Resolves once the cards can actually be drawn, or straight away without a scene.
export const ready = Promise.all([loadImages(), document.fonts.ready]).then(([images]) => {
  if (!renderer) return;
  cardImages = images;
  uploadAtlas();
});

syncNav();
if (!renderer) addEventListener('scroll', syncNav, { passive: true });

if (renderer) {
  requestAnimationFrame(frame);
  addEventListener('pointermove', e => {
    pointerX = (e.clientX / innerWidth) * 2 - 1;
    pointerY = (e.clientY / innerHeight) * 2 - 1;
    pointerMoved = performance.now();
  });
  addEventListener('pointerdown', e => {
    if (reducedMotion || e.target.closest('a,button')) return;
    const hit = hamsterBoxes().some(([l, r, t, b]) => e.clientX > l && e.clientX < r && e.clientY > t && e.clientY < b);
    if (hit) motion.poke();
  });
}

const queueButton = document.getElementById('qk');
const queueLabel = document.getElementById('ql');
queueButton.onclick = () => {
  queueTarget = queueTarget >= 8 ? 0 : queueTarget + 1;
  queueLabel.textContent = queueTarget >= 8 ? UI_TEXT.queueReset : UI_TEXT.queueNext;
};

initLayoutDemo(mode => {
  layoutVerticalTarget = mode === 'horizontal' ? 0 : 1;
  layout.measureObstacles();
});

const filterRow = document.getElementById('fl');
filterRow.innerHTML = FILTERS.map(
  ([kind, label]) => `<button class="k" data-k="${kind}" aria-pressed="${kind === activeFilter}">${label}</button>`,
).join('');
const filterButtons = [...filterRow.querySelectorAll('.k')];
filterButtons.forEach(button => {
  button.onclick = () => {
    activeFilter = button.dataset.k;
    filterButtons.forEach(other => other.setAttribute('aria-pressed', other === button));
  };
});

const lockButton = document.getElementById('lk');
lockButton.onclick = () => {
  lockTarget = 1 - lockTarget;
  lockButton.textContent = lockTarget ? UI_TEXT.unlock : UI_TEXT.lock;
};

if (SITE_CONFIG.macDownloadUrl) {
  document.querySelectorAll('[data-mac-download]').forEach(el => {
    el.setAttribute('href', SITE_CONFIG.macDownloadUrl);
  });
}
if (SITE_CONFIG.creemCheckoutUrl) {
  document.querySelectorAll('[data-creem-buy]').forEach(el => {
    el.setAttribute('href', checkoutUrl);
    el.setAttribute('target', '_blank');
    el.setAttribute('rel', 'noopener');
    el.textContent = onSale ? UI_TEXT.buyNowSale : UI_TEXT.buyNow;
  });
}

const shortcutList = document.getElementById('kl');
const osButtons = [...document.querySelectorAll('#os .k')];
// column is 1 for macOS and 2 for Windows, matching SHORTCUTS rows.
function showShortcuts(column) {
  shortcutList.innerHTML = SHORTCUTS.map(k => `<div><span>${k[0]}</span><kbd>${k[column]}</kbd></div>`).join('');
  osButtons.forEach((button, i) => button.setAttribute('aria-pressed', i === column - 1));
  layout.measureObstacles();
}
osButtons.forEach((button, i) => (button.onclick = () => showShortcuts(i + 1)));
showShortcuts(1);

// --- hooks for scripts/check-overlap.py ---

export const sectionTops = () => layout.sectionTops;
export const isFlat = () => layout.metrics.flat;
export const copyZooms = layout.copyZooms;

export function setTime(t) {
  time = t;
}

// x and y run -1 .. 1 across the viewport. Sets the smoothed value too, so a
// checker gets a settled frame instead of one mid-ease.
export function setPointer(x, y) {
  pointerX = tiltX = x;
  pointerY = tiltY = y;
}

// Where the hamster is on screen, in pixels: [left, right, top, bottom].
export const hamsterBoxes = () => hamsters.map(({ p, s, lift }) => {
  const k = focalLength(innerHeight) / (CAMERA_Z - p[2]);
  const x = innerWidth / 2 + p[0] * k;
  const y = innerHeight / 2 - p[1] * k - (lift * innerHeight) / 2;
  return [x + EXTENT.left * s * k, x + EXTENT.right * s * k, y - EXTENT.top * s * k, y - EXTENT.bottom * s * k];
});
