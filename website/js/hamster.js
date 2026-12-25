// The hamster from the app icon, cut into flat layers. The renderer stacks them
// at different depths, so the head turns a little when the pointer moves.
// Shapes are on the icon's 1024 grid; keep them in step with
// packaging/icon/AppIcon.icon.

const FUR = '#FF9A2B';
const CREAM = '#FFF4DF';
const INK = '#24170E';
const PINK = '#E0695C';

const circle = (x, y, r) => `M${x - r} ${y}a${r} ${r} 0 1 0 ${2 * r} 0a${r} ${r} 0 1 0 ${-2 * r} 0Z`;

const ear = x => [[FUR, circle(x, 286, 92)], [PINK, circle(x, 286, 44)]];
const HEAD = [[FUR, 'M512 176C700 176 816 290 850 466C866 552 866 650 850 724C832 802 784 836 724 836H300C240 836 192 802 174 724C158 650 158 552 174 466C208 290 324 176 512 176Z']];
const TEETH = [['#FFFFFF', 'M460 560H507V634Q507 650 491 650H482Q460 650 460 628ZM517 560H564V628Q564 650 542 650H533Q517 650 517 634Z']];
const MUZZLE = [
  [CREAM, 'M512 388C590 388 628 438 628 490C628 550 580 584 512 584C444 584 396 550 396 490C396 438 434 388 512 388Z'],
  [PINK, 'M476 418H548C580 418 592 448 574 470L540 504C524 518 500 518 484 504L450 470C432 448 444 418 476 418Z'],
];
const EYES = [[INK, circle(318, 440, 52) + circle(706, 440, 52)]];

// A cheek is a card with round corners, tipped 5 degrees outwards.
function cheek(ctx, side) {
  ctx.translate(side < 0 ? 291 : 733, 716);
  ctx.rotate((-side * 5 * Math.PI) / 180);
  ctx.beginPath();
  ctx.roundRect(-199, -150, 398, 300, 92);
  ctx.fillStyle = CREAM;
  ctx.fill();
}

function asleep(ctx) {
  ctx.strokeStyle = INK;
  ctx.lineWidth = 26;
  ctx.lineCap = 'round';
  ctx.beginPath();
  for (const x of [318, 706]) {
    ctx.moveTo(x - 50, 434);
    ctx.quadraticCurveTo(x, 484, x + 50, 434);
  }
  ctx.stroke();
}

const shapes = list => ctx => {
  for (const [fill, path] of list) {
    ctx.fillStyle = fill;
    ctx.fill(new Path2D(path));
  }
};

// Back to front. depth is in hamster widths. part names the entry in the pose
// from hamster-motion.js that moves the layer, about anchor: in hamster widths
// from the centre, y up.
export const LAYERS = [
  { draw: shapes(ear(256)), depth: -0.05, part: 'earL', anchor: [-0.19, 0.17] },
  { draw: shapes(ear(768)), depth: -0.05, part: 'earR', anchor: [0.19, 0.17] },
  { draw: shapes(HEAD), depth: 0, shadow: true },
  { draw: ctx => cheek(ctx, -1), depth: 0.07, shadow: true, part: 'cheekL', anchor: [-0.03, -0.06] },
  { draw: ctx => cheek(ctx, 1), depth: 0.07, shadow: true, part: 'cheekR', anchor: [0.03, -0.06] },
  { draw: shapes(TEETH), depth: 0.09, part: 'mouth' },
  { draw: shapes(MUZZLE), depth: 0.11, part: 'mouth' },
  { draw: shapes(EYES), depth: 0.06, part: 'eyes', anchor: [0, 0.07] },
];

// The neck: the head turns and squashes about this height.
export const NECK = -0.32;

// The room it needs at rest plus its swing, as shares of its width.
export const EXTENT = { left: -0.45, right: 0.45, top: 0.37, bottom: -0.38 };

// Draws the whole face, asleep, into a size x size box at the origin.
export function drawSleeping(ctx, size) {
  for (const layer of LAYERS) {
    ctx.save();
    ctx.scale(size / 1024, size / 1024);
    if (layer.part === 'eyes') asleep(ctx);
    else layer.draw(ctx);
    ctx.restore();
  }
}

export const SHEET_COLUMNS = 4;
export const SHEET_ROWS = 2;

// One transparent canvas with a tile per layer.
export function buildSheet(tileSize) {
  const canvas = document.createElement('canvas');
  canvas.width = tileSize * SHEET_COLUMNS;
  canvas.height = tileSize * SHEET_ROWS;
  const ctx = canvas.getContext('2d');
  const k = tileSize / 1024;
  LAYERS.forEach((layer, i) => {
    ctx.save();
    ctx.translate((i % SHEET_COLUMNS) * tileSize, Math.floor(i / SHEET_COLUMNS) * tileSize);
    ctx.beginPath();
    ctx.rect(0, 0, tileSize, tileSize);
    ctx.clip();
    ctx.scale(k, k);
    if (layer.shadow) {
      ctx.shadowColor = 'rgba(20,16,50,.30)';
      ctx.shadowBlur = 34 * k;
      ctx.shadowOffsetY = 14 * k;
    }
    layer.draw(ctx);
    ctx.restore();
  });
  return canvas;
}
