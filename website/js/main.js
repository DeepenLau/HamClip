// Wires the page together: owns the interaction state, runs the frame loop, and
// hands finished instance data to the renderer.

import { buildAtlas, kindForInstance, loadImages, tileForInstance } from './cards.js';
import { FILTERS, SHORTCUTS } from './content.js';
import { createDodger } from './dodge.js';
import * as layout from './layout.js';
import { clamp01, quatNlerp, quatRotate, smootherstep } from './math.js';
import { FLOATS_PER_CARD, createRenderer } from './renderer.js';
import { SCREENS } from './screens.js';
import { initTheme, isDark } from './theme.js';

export const CARD_COUNT = 96;
export { FLOATS_PER_CARD, quatRotate };

const BG_LIGHT = [236 / 255, 238 / 255, 242 / 255];
const BG_DARK = [11 / 255, 12 / 255, 16 / 255];

// How long a lost GPU context may take to come back before the page stops waiting.
const CONTEXT_WAIT_MS = 3000;

const reducedMotion = matchMedia('(prefers-reduced-motion:reduce)').matches;
const root = document.documentElement;
const renderer = createRenderer(document.getElementById('gl'));
const dodger = createDodger(CARD_COUNT, reducedMotion);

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
let lockTarget = 0;
let lockEased = 0;
let activeFilter = FILTERS[0][0];
let screenProgress = 0;
let lastFrame = 0;
let darkAmount = isDark() ? 1 : 0;
let intro = reducedMotion ? 1 : 0;
const match = new Float32Array(CARD_COUNT);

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
  renderer.setAtlas(buildAtlas(cardImages, renderer.atlasTileSize()));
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
  queueEased = reducedMotion ? queueTarget : queueEased + (queueTarget - queueEased) * (1 - Math.exp(-dt * 7));
  lockEased = reducedMotion ? lockTarget : lockEased + (lockTarget - lockEased) * (1 - Math.exp(-dt * 4.5));
  const darkTarget = isDark() ? 1 : 0;
  darkAmount = reducedMotion ? darkTarget : darkAmount + (darkTarget - darkAmount) * (1 - Math.exp(-dt * 7.5));
  intro = Math.min(1, intro + dt / 1.9);

  const background = [
    BG_LIGHT[0] + (BG_DARK[0] - BG_LIGHT[0]) * darkAmount,
    BG_LIGHT[1] + (BG_DARK[1] - BG_LIGHT[1]) * darkAmount,
    BG_LIGHT[2] + (BG_DARK[2] - BG_LIGHT[2]) * darkAmount,
  ];

  layout.updateNavMask();

  const H = innerHeight;
  const current = Math.min(SCREENS.length - 2, Math.floor(screenProgress));
  const blend = screenProgress - current;
  const nearby = layout.metrics.flat
    ? []
    : layout.obstacles.filter(o => o.B - scrollY > -H * 0.25 && o.t - scrollY < H * 1.25);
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
  scene.lock = lockEased;

  for (let i = 0; i < CARD_COUNT; i++) {
    match[i] += ((!activeFilter || kindForInstance(i) === activeFilter ? 1 : 0) - match[i]) * 0.14;
    // Cards hand over to the next formation one at a time, in a scrambled order.
    const e = smootherstep(clamp01(blend * 1.55 - 0.55 * (((i * 37) % CARD_COUNT) / CARD_COUNT)));
    const from = SCREENS[current].formation(i, scene);
    let card = from;
    if (e > 0) {
      const to = SCREENS[current + 1].formation(i, scene);
      card = {
        p: from.p.map((v, j) => v + (to.p[j] - v) * e),
        q: quatNlerp(from.q, to.q, e),
        s: from.s + (to.s - from.s) * e,
        sh: from.sh + (to.sh - from.sh) * e,
        dim: (from.dim || 0) + ((to.dim || 0) - (from.dim || 0)) * e,
      };
      // Bow towards the camera mid-handover so crossing cards do not shear through each other.
      card.p[2] += Math.sin(e * Math.PI) * 1.3;
    }
    if (intro < 1) {
      const g = smootherstep(clamp01(intro * 1.7 - (0.7 * i) / CARD_COUNT));
      card.p[2] -= (1 - g) * 26;
      card.p[0] += (1 - g) * 6 * Math.sin(i);
      card.p[1] += (1 - g) * 5 * Math.cos(i * 2.1);
    }
    const lift = liftA + (liftB - liftA) * e;
    dodger.dodge(i, card, lift, Math.min(1, e * (1 - e) * 9), nearby, dt);
    instances.set(
      [...card.p, card.s, ...card.q, tileForInstance(i), card.dim || 0, card.sh || 0, lift],
      i * FLOATS_PER_CARD,
    );
  }

  renderer.draw(instances, { aspect: layout.metrics.aspect, background, dark: darkAmount });
}

// Resolves once the cards can actually be drawn, or straight away without a scene.
export const ready = Promise.all([loadImages(), document.fonts.ready]).then(([images]) => {
  if (!renderer) return;
  cardImages = images;
  uploadAtlas();
});

if (renderer) {
  requestAnimationFrame(frame);
  addEventListener('pointermove', e => {
    pointerX = (e.clientX / innerWidth) * 2 - 1;
    pointerY = (e.clientY / innerHeight) * 2 - 1;
  });
}

const queueButton = document.getElementById('qk');
const queueLabel = document.getElementById('ql');
queueButton.onclick = () => {
  queueTarget = queueTarget >= 8 ? 0 : queueTarget + 1;
  queueLabel.textContent = queueTarget >= 8 ? '贴完了，再来一遍' : '贴出下一张';
};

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
  lockButton.textContent = lockTarget ? '打开' : '锁上';
};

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
