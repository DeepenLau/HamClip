// Everything that depends on the viewport: camera metrics, how far the copy has
// to shrink, where each section starts, and the boxes the cards must dodge.

import { halfViewWidth } from './math.js';
import { SCREENS, pasteBarOffset, screenIndex } from './screens.js';

const root = document.documentElement;
const sections = [...document.querySelectorAll('section')];
const pins = sections.map(s => s.querySelector('.pin'));
const pasteSection = sections[screenIndex('paste')];
const findPin = pins[screenIndex('find')];
const navMasked = pins.map(() => false);

// On while there is no scene to scroll through: no WebGL2, or its context is gone.
let flatOnly = false;

export const metrics = {
  mobile: false,
  aspect: 1.6,
  halfWidth: 6.05,
  scaleFit: 1,
  // True when the viewport is too short to pin a screenful of copy, so the page
  // scrolls normally and the canvas fades out.
  flat: false,
  // World x where the search wall may start: just right of the find copy.
  wallX: 0,
};

export let sectionTops = [];
export let obstacles = [];
// What the hamster dodges. It steers around whole blocks of copy but only shrinks
// for the actual text, so it can sit in a gap inside a block.
export let textBoxes = [];

export function setFlatOnly(on) {
  flatOnly = on;
}

// Runs a change that moves the sections, then scrolls so that whatever the
// visitor was reading stays where it was on screen.
export function keepingPlace(change) {
  const middle = innerHeight / 2;
  const distance = copy => {
    const box = copy.getBoundingClientRect();
    return Math.max(box.top - middle, middle - box.bottom, 0);
  };
  const copies = pins.flatMap(pin => [...pin.querySelectorAll('.copy')]);
  const reading = copies.reduce((best, copy) => (distance(copy) < distance(best) ? copy : best));
  const before = reading.getBoundingClientRect().top;
  change();
  scrollBy({ top: reading.getBoundingClientRect().top - before, behavior: 'instant' });
}

export function measureViewport() {
  metrics.aspect = innerWidth / innerHeight;
  metrics.halfWidth = halfViewWidth(metrics.aspect);
  metrics.scaleFit = Math.min(1, Math.max(0.72, metrics.aspect / 1.55));
  metrics.mobile = innerWidth < 861;
  sectionTops = sections.map(s => s.offsetTop);
  pasteSection.style.setProperty('--by', pasteBarOffset(metrics.mobile, innerHeight) + 'px');
}

// Shrinks each copy block until it fits the room its screen leaves it. If any
// block would have to shrink past 62%, or the viewport is very short, the whole
// page falls back to flat scrolling instead.
export function fitText() {
  const H = innerHeight;

  if (flatOnly) {
    metrics.flat = true;
    root.classList.add('flat');
    resetZooms();
  } else {
    root.classList.remove('flat');
    metrics.flat = false;
    let need = 1;
    pins.forEach((pin, i) => {
      const screen = SCREENS[i];
      [...pin.querySelectorAll('.copy')].forEach((copy, j) => {
        copy.style.zoom = 1;
        const room = screen.textRoom
          ? screen.textRoom(pin, j, { mobile: metrics.mobile, viewportHeight: H })
          : H * (metrics.mobile ? screen.room.mobile : screen.room.desktop);
        let zoom = 1;
        for (let n = 0; n < 4; n++) {
          const h = copy.getBoundingClientRect().height;
          if (h <= room) break;
          zoom *= Math.max(0.6, Math.sqrt(room / h) * 0.995);
          copy.style.zoom = zoom;
        }
        need = Math.min(need, zoom);
      });
    });
    if (H < 520 || need < 0.62) {
      metrics.flat = true;
      root.classList.add('flat');
      resetZooms();
    }
  }

  const right = Math.max(
    ...[...findPin.querySelectorAll('h2,.p,.k')].map(e => {
      const range = document.createRange();
      range.selectNodeContents(e);
      return range.getBoundingClientRect().right + (e.matches('.k') ? 22 : 0);
    }),
  );
  metrics.wallX = ((right / innerWidth) * 2 - 1) * metrics.halfWidth + 0.78;

  sectionTops = sections.map(s => s.offsetTop);
}

function resetZooms() {
  pins.forEach(pin => pin.querySelectorAll('.copy').forEach(copy => (copy.style.zoom = 1)));
}

// Text boxes in document coordinates, so a frame only has to subtract scrollY.
// push: the cards may slide sideways to get out of the way; otherwise they may
// only shrink.
export function measureObstacles() {
  obstacles = [];
  textBoxes = [];
  const pageY = scrollY;

  const add = (list, elements, margin, push) => {
    let L = 1e9;
    let R = -1e9;
    let top = 1e9;
    let bottom = -1e9;
    for (const el of elements) {
      const range = document.createRange();
      range.selectNodeContents(el);
      // Wrapped text is measured line by line, so a short last line is not an obstacle.
      const boxes = el.matches('h1,h2,.p,.dl-meta') ? range.getClientRects() : [el.getBoundingClientRect()];
      for (const b of boxes) {
        if (!b.width || !b.height) continue;
        L = Math.min(L, b.left);
        R = Math.max(R, b.right);
        top = Math.min(top, b.top);
        bottom = Math.max(bottom, b.bottom);
      }
    }
    if (R > L) {
      list.push({ L: L - margin, R: R + margin, t: top + pageY - margin, B: bottom + pageY + margin, push });
    }
  };

  pins.forEach(pin => {
    pin.querySelectorAll('.copy').forEach(copy => {
      const parts = [...copy.querySelectorAll('h1,h2,.p,.dl-meta,.sale-tag,.btn,.k,.key,.kl,.facts p,.plan,pre,footer a,footer span')];
      add(obstacles, parts, 14, true);
      parts.forEach(part => add(textBoxes, [part], 10, false));
    });
    const bar = pin.querySelector('.bar');
    if (bar && !metrics.flat) add(obstacles, [bar], 8, false);
    const stage = pin.querySelector('.layout-stage');
    if (stage) {
      add(obstacles, [stage], 16, true);
      add(textBoxes, [stage], 14, false);
    }
  });
  textBoxes.push(...obstacles.filter(o => o.push).map(o => ({ ...o, steerOnly: true })));
}

// Scroll position as a screen index plus a 0..1 crossfade to the next screen.
export function progress() {
  const y = scrollY;
  for (let i = 0; i < SCREENS.length - 1; i++) {
    const a = sectionTops[i];
    const b = sectionTops[i + 1];
    if (y < b) {
      const f = (y - a) / (b - a);
      return i + Math.max(0, Math.min(1, (f - 0.10) / 0.80));
    }
  }
  return SCREENS.length - 1;
}

// Fades a copy block out before it would scroll under the nav bar.
export function updateNavMask() {
  pins.forEach((pin, i) => {
    const cut = scrollY - sectionTops[i] + 54;
    const masked = cut > 54 && cut < pin.offsetHeight + 60;
    if (masked) pin.style.setProperty('--c', cut + 'px');
    if (navMasked[i] !== masked) {
      navMasked[i] = masked;
      pin.classList.toggle('under', masked);
    }
  });
}

// For scripts/check-overlap.py: the zoom fitText settled on, per copy block.
export function copyZooms() {
  return pins
    .map(pin => [...pin.querySelectorAll('.copy')].map(copy => (+copy.style.zoom).toFixed(2)).join('/'))
    .join(' ');
}
