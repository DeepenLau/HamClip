// The clipboard cards: their content, how one is painted on a 2D canvas, and the
// 4x4 atlas the renderer samples. Sizes and colour rules come from internal/ui
// (tone.go, card_view.go).

import { IS_EN } from './content.js';
import { drawSleeping } from './hamster.js';

// app key -> [display name, accent colour]
const APPS_ZH = {
  chat: ['聊天', '#C2185B'],
  edit: ['编辑器', '#6B4FD8'],
  photo: ['照片', '#2E9E63'],
  web: ['浏览器', '#2F6FE4'],
  term: ['终端', '#2A3AA8'],
  note: ['备忘录', '#C98A00'],
  drop: ['取色器', '#7A4FD0'],
  file: ['文件', '#1E8FE0'],
  mail: ['邮件', '#1B7FC4'],
};

const APPS_EN = {
  chat: ['Chat', '#C2185B'],
  edit: ['Editor', '#6B4FD8'],
  photo: ['Photos', '#2E9E63'],
  web: ['Browser', '#2F6FE4'],
  term: ['Terminal', '#2A3AA8'],
  note: ['Notes', '#C98A00'],
  drop: ['Color', '#7A4FD0'],
  file: ['Files', '#1E8FE0'],
  mail: ['Mail', '#1B7FC4'],
};

const APPS = IS_EN ? APPS_EN : APPS_ZH;

// The 15 cards the atlas holds. Tile 15 is the card back, drawn by buildAtlas.
const CARDS_ZH = [
  { app: 'chat', k: 'text', t: '周五 18:00 前确认方案', ago: '1 分钟前' },
  { app: 'photo', k: 'image', src: 'noon', m: '1440 × 900', ago: '4 分钟前' },
  { app: 'drop', k: 'color', t: '#12B981', m: '18, 185, 129', ago: '9 分钟前' },
  { app: 'edit', k: 'code', t: 'func Select(i int) {\n  if i < 0 {\n    return\n  }\n  r.selected = i\n}', ago: '12 分钟前' },
  { app: 'web', k: 'link', h: 'SQLite FTS5 Extension', t: 'sqlite.org/fts5.html', m: 'sqlite.org', ago: '22 分钟前' },
  { app: 'photo', k: 'image', src: 'sunset', m: '1440 × 900', ago: '31 分钟前' },
  { app: 'note', k: 'text', t: '5555-0142', ago: '47 分钟前' },
  { app: 'drop', k: 'color', t: '#F0A31C', m: '240, 163, 28', ago: '1 小时前' },
  { app: 'photo', k: 'image', src: 'receipt', m: '720 × 560', ago: '2 小时前', ocr: '合计' },
  { app: 'file', k: 'link', h: '报价单-12月.pdf', t: '文稿/客户', m: '1 个文件', ago: '2 小时前' },
  { app: 'mail', k: 'text', t: '报价有效期到月底，周五之前下单可以按这个价格走。', ago: '3 小时前' },
  { app: 'drop', k: 'color', t: '#1296DB', m: '18, 150, 219', ago: '5 小时前' },
  { app: 'photo', k: 'image', src: 'night', m: '1440 × 900', ago: '昨天' },
  { app: 'term', k: 'code', t: 'git log --oneline\nmain..HEAD', ago: '昨天' },
  { app: 'chat', k: 'text', t: '收到，我看完今天回复你。', ago: '昨天' },
];

const CARDS_EN = [
  { app: 'chat', k: 'text', t: 'Confirm the plan by Fri 18:00', ago: '1m ago' },
  { app: 'photo', k: 'image', src: 'noon', m: '1440 × 900', ago: '4m ago' },
  { app: 'drop', k: 'color', t: '#12B981', m: '18, 185, 129', ago: '9m ago' },
  { app: 'edit', k: 'code', t: 'func Select(i int) {\n  if i < 0 {\n    return\n  }\n  r.selected = i\n}', ago: '12m ago' },
  { app: 'web', k: 'link', h: 'SQLite FTS5 Extension', t: 'sqlite.org/fts5.html', m: 'sqlite.org', ago: '22m ago' },
  { app: 'photo', k: 'image', src: 'sunset', m: '1440 × 900', ago: '31m ago' },
  { app: 'note', k: 'text', t: '5555-0142', ago: '47m ago' },
  { app: 'drop', k: 'color', t: '#F0A31C', m: '240, 163, 28', ago: '1h ago' },
  { app: 'photo', k: 'image', src: 'receipt', m: '720 × 560', ago: '2h ago', ocr: 'Total' },
  { app: 'file', k: 'link', h: 'Proposal-Dec.pdf', t: 'Documents/Clients', m: '1 file', ago: '2h ago' },
  { app: 'mail', k: 'text', t: 'The quote holds until month end if confirmed by Friday.', ago: '3h ago' },
  { app: 'drop', k: 'color', t: '#1296DB', m: '18, 150, 219', ago: '5h ago' },
  { app: 'photo', k: 'image', src: 'night', m: '1440 × 900', ago: 'Yesterday' },
  { app: 'term', k: 'code', t: 'git log --oneline\nmain..HEAD', ago: 'Yesterday' },
  { app: 'chat', k: 'text', t: 'Got it, I will reply today after reading.', ago: 'Yesterday' },
];

export const CARDS = IS_EN ? CARDS_EN : CARDS_ZH;

// Which card each of the 96 instances shows. Repeating a 23-long sequence over
// 96 instances keeps neighbours from pairing up the same way twice.
const TILE_SEQUENCE = [1, 0, 2, 5, 3, 7, 12, 4, 11, 8, 10, 2, 1, 13, 7, 5, 9, 11, 12, 6, 14, 8, 2];
export const tileForInstance = i => TILE_SEQUENCE[i % TILE_SEQUENCE.length];
export const kindForInstance = i => CARDS[tileForInstance(i)].k;

const IMAGE_URLS = {
  noon: new URL('../img/noon.jpg', import.meta.url),
  sunset: new URL('../img/sunset.jpg', import.meta.url),
  receipt: new URL('../img/receipt.jpg', import.meta.url),
  night: new URL('../img/night.jpg', import.meta.url),
};

// A missing image must not take the whole scene down: stand in a flat tile so
// drawImage still has something with a width and a height.
function placeholderImage() {
  const c = document.createElement('canvas');
  c.width = c.height = 2;
  const x = c.getContext('2d');
  x.fillStyle = '#E7E9EE';
  x.fillRect(0, 0, 2, 2);
  return c;
}

export function loadImages() {
  const entries = Object.entries(IMAGE_URLS).map(([key, url]) => new Promise(resolve => {
    const img = new Image();
    img.onload = () => resolve([key, img]);
    img.onerror = () => resolve([key, placeholderImage()]);
    img.src = url;
  }));
  return Promise.all(entries).then(Object.fromEntries);
}

const srgbToLinear = v => (v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4);
const hexToRgb = h => [1, 3, 5].map(i => parseInt(h.slice(i, i + 2), 16) / 255);

// Chroma and hue of a hex colour in OKLCh.
function chromaHue(hex) {
  const [r, g, b] = hexToRgb(hex).map(srgbToLinear);
  const cbrt = Math.cbrt;
  const l = cbrt(0.4122 * r + 0.5363 * g + 0.0515 * b);
  const m = cbrt(0.2119 * r + 0.6807 * g + 0.1074 * b);
  const s = cbrt(0.0883 * r + 0.2817 * g + 0.63 * b);
  const a = 1.978 * l - 2.4286 * m + 0.4506 * s;
  const d = 0.0259 * l + 0.7828 * m - 0.8087 * s;
  return [Math.hypot(a, d), (Math.atan2(d, a) * 180) / Math.PI];
}

// Keep an accent's hue, clamp its chroma, and set a new lightness.
function tone(hex, lightness, maxChroma, alpha = 1) {
  const [chroma, hue] = chromaHue(hex);
  return `oklch(${lightness} ${Math.min(chroma, maxChroma)} ${hue} / ${alpha})`;
}

function luminance(hex) {
  const [r, g, b] = hexToRgb(hex).map(srgbToLinear);
  return r * 0.2126 + g * 0.7152 + b * 0.0722;
}

const UI_FONT = '-apple-system,"PingFang SC","Segoe UI",HamClipSans,sans-serif';
const MONO_FONT = 'ui-monospace,"SF Mono",Menlo,Consolas,monospace';

export function roundRect(ctx, x, y, w, h, r) {
  ctx.beginPath();
  ctx.roundRect(x, y, w, h, r);
}

// Greedy wrap that also breaks between CJK characters, which measureText handles
// one code point at a time.
function wrapText(ctx, text, width) {
  const out = [];
  for (const line of text.split('\n')) {
    let s = '';
    for (const c of line) {
      if (ctx.measureText(s + c).width > width) {
        out.push(s);
        s = c.trim();
      } else {
        s += c;
      }
    }
    out.push(s);
  }
  return out;
}

// Paints one card into a size x size box whose top-left corner is the origin.
export function drawCard(ctx, card, size, images, options = {}) {
  const u = size / 260;
  const [appName, accent] = APPS[card.app];
  const radius = 20 * u;

  ctx.save();
  roundRect(ctx, 0, 0, size, size, options.square ? 0 : radius);
  ctx.clip();
  ctx.fillStyle = '#fff';
  ctx.fillRect(0, 0, size, size);

  const header = ctx.createLinearGradient(0, 0, 0, 46 * u);
  header.addColorStop(0, tone(accent, 0.945, 0.05));
  header.addColorStop(1, '#ffffff');
  ctx.fillStyle = header;
  ctx.fillRect(0, 0, size, 46 * u);

  ctx.fillStyle = accent;
  roundRect(ctx, 13 * u, 13 * u, 18 * u, 18 * u, 5 * u);
  ctx.fill();
  ctx.fillStyle = '#fff';
  ctx.beginPath();
  ctx.arc(22 * u, 22 * u, 4 * u, 0, 7);
  ctx.fill();

  ctx.textBaseline = 'middle';
  ctx.fillStyle = tone(accent, 0.32, 0.09);
  ctx.font = `600 ${13.5 * u}px ${UI_FONT}`;
  ctx.fillText(appName, 38 * u, 22.5 * u);
  ctx.font = `400 ${12.5 * u}px ${UI_FONT}`;
  ctx.textAlign = 'right';
  ctx.fillText(card.ago, size - 14 * u, 22.5 * u);
  ctx.textAlign = 'left';

  const bx = 6 * u;
  const by = 44 * u;
  const bw = size - 12 * u;
  const bh = size - 82 * u;
  ctx.fillStyle = '#0d1016';

  if (card.k === 'image' || card.k === 'color') {
    ctx.save();
    roundRect(ctx, bx, by, bw, bh, 14 * u);
    ctx.clip();
    if (card.k === 'color') {
      ctx.fillStyle = card.t;
      ctx.fillRect(bx, by, bw, bh);
      ctx.fillStyle = luminance(card.t) > 0.19 ? '#0d1f18' : '#fff';
      ctx.font = `700 ${20 * u}px ${UI_FONT}`;
      ctx.textAlign = 'center';
      ctx.fillText(card.t, size / 2, by + bh / 2);
    } else {
      const im = images[card.src];
      const k = Math.max(bw / im.width, bh / im.height);
      ctx.drawImage(im, bx + (bw - im.width * k) / 2, by + (bh - im.height * k) / 2, im.width * k, im.height * k);
    }
    ctx.restore();
  } else if (card.k === 'link') {
    ctx.font = `600 ${17 * u}px ${UI_FONT}`;
    const lines = wrapText(ctx, card.h, size - 32 * u);
    lines.forEach((t, i) => ctx.fillText(t, 16 * u, (62 + i * 23) * u));
    ctx.fillStyle = '#596270';
    ctx.font = `400 ${13 * u}px ${UI_FONT}`;
    ctx.fillText(card.t, 16 * u, (62 + lines.length * 23) * u);
  } else {
    const code = card.k === 'code';
    const big = !code && [...card.t].length < 12;
    const fontSize = big ? 30 : code ? 14.5 : 18;
    const lineHeight = big ? 36 : code ? 21 : 26;
    ctx.font = `${big ? 600 : 400} ${fontSize * u}px ${code ? MONO_FONT : UI_FONT}`;
    wrapText(ctx, card.t, size - 32 * u)
      .slice(0, 7)
      .forEach((t, i) => ctx.fillText(t, 16 * u, (62 + i * lineHeight) * u));
  }

  ctx.textAlign = 'left';
  ctx.fillStyle = '#596270';
  ctx.font = `400 ${12.5 * u}px ${UI_FONT}`;
  ctx.fillText(card.m || [...card.t].length + (IS_EN ? ' chars' : ' 个字符'), 15 * u, size - 19 * u);
  ctx.restore();
}

// One canvas holding 16 square tiles in a 4x4 grid: the 15 cards plus the
// back the shader shows on every card that is turned away: the hamster, asleep.
export function buildAtlas(images, tileSize) {
  const s = tileSize;
  const canvas = document.createElement('canvas');
  canvas.width = canvas.height = s * 4;
  const x = canvas.getContext('2d');
  x.imageSmoothingEnabled = true;
  x.imageSmoothingQuality = 'high';
  x.fillStyle = '#fff';
  x.fillRect(0, 0, canvas.width, canvas.width);

  for (let i = 0; i < 16; i++) {
    x.save();
    x.translate((i % 4) * s, (i >> 2) * s);
    if (i < 15) {
      drawCard(x, CARDS[i], s, images, { square: 1 });
    } else {
      const g = x.createLinearGradient(0, 0, 0, s);
      g.addColorStop(0, '#4C86FF');
      g.addColorStop(1, '#1D52E6');
      x.fillStyle = g;
      x.fillRect(0, 0, s, s);
      x.translate(s * 0.11, s * 0.10);
      drawSleeping(x, s * 0.78);
    }
    x.restore();
  }
  return canvas;
}
