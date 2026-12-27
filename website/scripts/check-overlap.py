#!/usr/bin/env python3
"""Check that no card or hamster ever covers the copy, and that no copy is clipped.

Serves website/ on a free local port and drives it with Playwright:

  static  reduced motion, every 4% of a viewport height from top to bottom,
          at three fixed times and pointer positions. Catches text covered by a
          card, text running off the right edge, and text that does not fit its
          screen.
  live    real wheel scrolling with animation on, checked on every frame.
  nogl    the page with WebGL2 taken away: it must still load and lay out flat.
  lost    the WebGL context dropped midway: the scene must come back exactly as
          it was, and the page must turn flat, in place, when it does not.

Exits non-zero if anything overlaps, anything is clipped, or the page errors.

  check-overlap.py                       the four shipped viewports
  check-overlap.py 1440x900 390x844      only these
  check-overlap.py --mode live --dark

Needs: pip install playwright && playwright install chromium
"""

import argparse
import functools
import http.server
import socketserver
import sys
import threading
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

from playwright.sync_api import sync_playwright

SITE = Path(__file__).resolve().parent.parent
DEFAULT_VIEWPORTS = ['1440x900', '1280x720', '390x844', '360x640']
CHROME_ARGS = ['--use-angle=metal', '--enable-gpu', '--ignore-gpu-blocklist']

# Every card corner is projected with the same camera the page uses.
STATIC_JS = r"""async () => {
 const m = await import('/js/main.js');
 await m.ready;
 const raf = () => new Promise(r => requestAnimationFrame(r));
 const pins = [...document.querySelectorAll('.pin')];
 const tops = m.sectionTops();
 const out = {};
 let checks = 0;
 // Text nodes per pin, so a hit can name the words it landed on.
 const txt = pins.map(p => {
   const a = [], w = document.createTreeWalker(p, 4);
   while (w.nextNode()) if (w.currentNode.data.trim()) a.push(w.currentNode);
   return a;
 });
 const inside = (q, x, y) => {
   let s = 0;
   for (let i = 0; i < 4; i++) {
     const a = q[i], b = q[(i + 1) % 4];
     const c = (b[0] - a[0]) * (y - a[1]) - (b[1] - a[1]) * (x - a[0]);
     if (Math.abs(c) < 1e-6) continue;
     if (s && Math.sign(c) !== s) return false;
     s = Math.sign(c);
   }
   return true;
 };
 const end = tops[tops.length - 1];
 for (const [t, px, py] of [[0, 0, 0], [5, 1, 1], [11, -1, -1]]) {
  for (let y = 0; y <= end; y += innerHeight * 0.04) {
   m.setTime(t); m.setPointer(px, py);
   scrollTo({ top: y, behavior: 'instant' });
   await raf();
   m.setTime(t);
   await raf();
   const Q = [];
   for (let i = 0; i < m.CARD_COUNT; i++) {
     const d = m.instances.subarray(i * m.FLOATS_PER_CARD, (i + 1) * m.FLOATS_PER_CARD);
     if (d[3] < 0.02) continue;
     const q = [d[4], d[5], d[6], d[7]];
     Q.push([[-1, -1], [1, -1], [1, 1], [-1, 1]].map(c => {
       const r = m.quatRotate(q, [c[0] * d[3] / 2, c[1] * d[3] / 2, 0]);
       const z = 12 - (r[2] + d[2]);
       const f = innerHeight / 2 / Math.tan(0.3054);
       return [innerWidth / 2 + (r[0] + d[0]) * f / z,
               innerHeight / 2 - (r[1] + d[1]) * f / z - d[11] * innerHeight / 2];
     }));
   }
   const hamsters = m.hamsterBoxes();
   pins.forEach((p, i) => {
     const o = +getComputedStyle(p).opacity;
     if (o < 0.08) return;
     for (const n of txt[i]) {
       if (!n.parentElement.getClientRects().length) continue;
       const g = document.createRange();
       g.selectNodeContents(n);
       for (const b of g.getClientRects()) {
         checks++;
         if (b.bottom < 0 || b.top > innerHeight) continue;
         if ((b.right > innerWidth && !n.parentElement.closest('.bar')) ||
             (Math.abs(y - tops[i]) < 1 && (b.bottom > innerHeight || b.top < 50))) {
           const k = 'clip ' + i;
           out[k] = (out[k] || 0) + 1;
         }
         if (!n.parentElement.closest('.bar') &&
             hamsters.some(([l, r, t, u]) => b.right > l && b.left < r && b.bottom > t && b.top < u)) {
           const k = 'hamster ' + i + ' ' + n.data.trim().slice(0, 8);
           out[k] = (out[k] || 0) + 1;
         }
         let hits = 0, samples = 0;
         for (let x = b.left + 2; x < b.right; x += 8)
           for (const yy of [b.top + b.height * 0.25, b.top + b.height * 0.7]) {
             samples++;
             if (Q.some(q => inside(q, x, yy))) hits++;
           }
         if (hits) {
           const k = 'hit ' + i + ' ' + n.data.trim().slice(0, 8);
           out[k] = Math.max(out[k] || 0, +(o * hits / samples).toFixed(2));
         }
       }
     }
   });
  }
 }
 return { flat: m.isFlat(), zoom: m.copyZooms(), checks, out };
}"""

LIVE_JS = r"""async () => {
 const m = await import('/js/main.js');
 await m.ready;
 const log = { frames: 0, bad: 0, max: 0, where: {}, ft: [] };
 window.__overlapLog = log;
 let last = performance.now();
 const txt = [...document.querySelectorAll(
   '.copy h1,.copy h2,.copy .p,.copy .dl-meta,.facts p,.plan-name,.plan-badge,.plan-price strong,.plan-price span,.plan-list li,.kl span,.kl kbd,pre,.btn,.k,.key,footer a')];
 const inside = (q, x, y) => {
   let s = 0;
   for (let i = 0; i < 4; i++) {
     const a = q[i], b = q[(i + 1) % 4];
     const c = (b[0] - a[0]) * (y - a[1]) - (b[1] - a[1]) * (x - a[0]);
     if (Math.abs(c) < 1e-6) continue;
     if (s && Math.sign(c) !== s) return false;
     s = Math.sign(c);
   }
   return true;
 };
 const loop = () => {
   requestAnimationFrame(loop);
   const now = performance.now();
   log.ft.push(now - last);
   last = now;
   log.frames++;
   const f = innerHeight / 2 / Math.tan(0.3054);
   const Q = [];
   for (let i = 0; i < m.CARD_COUNT; i++) {
     const d = m.instances.subarray(i * m.FLOATS_PER_CARD, (i + 1) * m.FLOATS_PER_CARD);
     if (d[3] < 0.02) continue;
     const q = [d[4], d[5], d[6], d[7]];
     Q.push([[-1, -1], [1, -1], [1, 1], [-1, 1]].map(c => {
       const r = m.quatRotate(q, [c[0] * d[3] / 2, c[1] * d[3] / 2, 0]);
       const z = 12 - (r[2] + d[2]);
       return [innerWidth / 2 + (r[0] + d[0]) * f / z,
               innerHeight / 2 - (r[1] + d[1]) * f / z - d[11] * innerHeight / 2];
     }));
   }
   let hits = 0;
   for (const e of txt) {
     const g = document.createRange();
     g.selectNodeContents(e);
     for (const b of g.getClientRects()) {
       if (b.bottom < 0 || b.top > innerHeight) continue;
       for (let x = b.left + 2; x < b.right; x += 10)
         for (const y of [b.top + b.height * 0.25, b.top + b.height * 0.7])
           if (Q.some(q => inside(q, x, y))) {
             hits++;
             const key = e.textContent.slice(0, 6);
             log.where[key] = (log.where[key] || 0) + 1;
           }
     }
   }
   const heads = m.hamsterBoxes();
   for (const e of txt) {
     const g = document.createRange();
     g.selectNodeContents(e);
     for (const b of g.getClientRects())
       if (heads.some(([l, r, t, u]) => Math.min(b.right, r) - Math.max(b.left, l) > 4 &&
                                       Math.min(b.bottom, u) - Math.max(b.top, t) > 4)) {
         hits++;
         const key = 'hamster over ' + e.textContent.slice(0, 6);
         log.where[key] = (log.where[key] || 0) + 1;
       }
   }
   if (hits) { log.bad++; log.max = Math.max(log.max, hits); }
 };
 requestAnimationFrame(loop);
}"""

# Takes WebGL2 away before any page script runs.
NO_WEBGL2_JS = r"""
const real = HTMLCanvasElement.prototype.getContext;
HTMLCanvasElement.prototype.getContext = function (type, ...rest) {
  if (type === 'webgl2') return null;
  return real.call(this, type, ...rest);
};
"""


class QuietHandler(http.server.SimpleHTTPRequestHandler):
    # Keep-alive, so several browsers at once do not exhaust the accept queue.
    protocol_version = 'HTTP/1.1'
    extensions_map = {
        **http.server.SimpleHTTPRequestHandler.extensions_map,
        '.js': 'text/javascript',
        '.css': 'text/css',
        '.woff2': 'font/woff2',
        '.webp': 'image/webp',
    }

    def log_message(self, *args):
        pass


class SiteServer(socketserver.ThreadingTCPServer):
    daemon_threads = True
    allow_reuse_address = True
    request_queue_size = 128


def serve(directory: Path):
    handler = functools.partial(QuietHandler, directory=str(directory))
    httpd = SiteServer(('127.0.0.1', 0), handler)
    threading.Thread(target=httpd.serve_forever, daemon=True).start()
    return httpd, f'http://127.0.0.1:{httpd.server_address[1]}/'


def open_page(browser, width, height, scheme, reduced):
    context = browser.new_context(
        viewport={'width': width, 'height': height},
        reduced_motion='reduce' if reduced else 'no-preference',
        color_scheme=scheme,
    )
    page = context.new_page()
    errors = []
    page.on('pageerror', lambda e: errors.append(f'pageerror: {e}'))
    page.on('console', lambda msg: errors.append(f'console: {msg.text}') if msg.type == 'error' else None)
    return page, errors


def check_static(browser, url, width, height, scheme):
    page, errors = open_page(browser, width, height, scheme, reduced=True)
    page.goto(url)
    result = page.evaluate(STATIC_JS)
    page.context.close()
    bad = result['out']
    line = (f"static {width}x{height} {scheme}: flat={result['flat']} "
            f"checks={result['checks']} zoom={result['zoom']}")
    return line, bad, errors


def check_live(browser, url, width, height, scheme, step, shots):
    page, errors = open_page(browser, width, height, scheme, reduced=False)
    page.goto(url)
    page.evaluate("async () => { const m = await import('/js/main.js'); await m.ready; }")
    page.wait_for_timeout(2200)
    page.evaluate(LIVE_JS)
    page.mouse.move(width * 0.6, height * 0.5)
    end = page.evaluate("async () => { const m = await import('/js/main.js'); const t = m.sectionTops(); return t[t.length-1]; }")
    steps = int(end / (height * step)) + 2
    for k in range(steps):
        page.mouse.wheel(0, height * step)
        page.wait_for_timeout(110)
        if shots:
            page.screenshot(path=str(Path(shots, f'live-{width}x{height}-{scheme}-{k:03d}.png')))
    page.wait_for_timeout(700)
    log = page.evaluate('window.__overlapLog')
    page.context.close()
    frame_ms = sorted(log.pop('ft')) or [0]
    bad = {}
    if log['bad']:
        bad['frames with something over text'] = log['bad']
        bad.update({'on ' + k: v for k, v in log['where'].items()})
    line = (f"live   {width}x{height} {scheme}: frames={log['frames']} bad={log['bad']} "
            f"max={log['max']} frame ms p50={frame_ms[len(frame_ms)//2]:.1f} "
            f"p95={frame_ms[int(len(frame_ms)*0.95)]:.1f}")
    return line, bad, errors


def check_nogl(browser, url, width, height, scheme):
    page, errors = open_page(browser, width, height, scheme, reduced=True)
    page.add_init_script(NO_WEBGL2_JS)
    page.goto(url)
    state = page.evaluate("""async () => {
      const m = await import('/js/main.js');
      await m.ready;
      const os = [...document.querySelectorAll('#os .k')];
      os[1].click();
      const windowsRow = document.querySelector('#kl kbd').textContent;
      os[0].click();
      const before = document.documentElement.dataset.theme === 'dark';
      document.getElementById('themeBtn').click();
      const flipped = (document.documentElement.dataset.theme === 'dark') !== before;
      document.getElementById('themeBtn').click();
      return {
        hasScene: m.hasScene,
        flat: m.isFlat(),
        canvasHidden: getComputedStyle(document.getElementById('gl')).display === 'none',
        shortcuts: document.querySelectorAll('#kl div').length,
        filters: document.querySelectorAll('#fl .k').length,
        windowsRow,
        macRow: document.querySelector('#kl kbd').textContent,
        themeToggles: flipped,
      };
    }""")
    page.context.close()
    bad = {}
    if state['hasScene']:
        bad['webgl2 was not actually disabled'] = 1
    if not state['flat'] or not state['canvasHidden']:
        bad['page did not fall back to flat with the canvas hidden'] = 1
    if state['shortcuts'] != 12 or state['filters'] != 5:
        bad['shortcut or filter list did not render'] = 1
    if state['windowsRow'] == state['macRow']:
        bad['the OS switch did not change the shortcuts'] = 1
    if not state['themeToggles']:
        bad['the theme toggle did nothing'] = 1
    return f"nogl   {width}x{height} {scheme}: {state}", bad, errors


LOST_JS = """() => {
  const gl = document.getElementById('gl').getContext('webgl2');
  const ext = window.__loseContext ||= gl.getExtension('WEBGL_lose_context');
  const copy = document.querySelector('#priv .copy');
  return {
    flat: document.documentElement.classList.contains('flat'),
    hidden: getComputedStyle(document.getElementById('gl')).display === 'none',
    lost: gl.isContextLost(),
    top: Math.round(copy.getBoundingClientRect().top),
  };
}"""


def check_lost(browser, url, width, height, scheme):
    page, errors = open_page(browser, width, height, scheme, reduced=True)
    page.goto(url)
    page.evaluate("""async () => {
      const m = await import('/js/main.js');
      await m.ready;
      m.setTime(4);
      const copy = document.querySelector('#priv .copy').getBoundingClientRect();
      scrollTo({ top: scrollY + copy.top - (innerHeight - copy.height) / 2, behavior: 'instant' });
    }""")
    page.wait_for_timeout(1500)
    start = page.evaluate(LOST_JS)
    drawn = page.screenshot()
    bad = {}

    def expect(step, flat, hidden):
        now = page.evaluate(LOST_JS)
        if (now['flat'], now['hidden'], now['lost']) != (flat, hidden, hidden):
            bad[f'{step}: wrong state'] = now
        if abs(now['top'] - start['top']) > 2:
            bad[f'{step}: the copy moved'] = f"{start['top']} -> {now['top']}"

    def lose():
        page.evaluate('__loseContext.loseContext()')
        page.wait_for_timeout(300)

    def restore(step):
        page.evaluate('__loseContext.restoreContext()')
        page.wait_for_timeout(1500)
        expect(step, flat=False, hidden=False)
        if page.screenshot() != drawn:
            bad[f'{step}: the scene looks different'] = 1

    expect('start', flat=False, hidden=False)
    lose()
    expect('just lost', flat=False, hidden=True)
    if page.screenshot() == drawn:
        bad['no cards were on screen to lose'] = 1
    restore('quick restore')
    lose()
    page.wait_for_timeout(3300)
    expect('not restored', flat=True, hidden=True)
    restore('late restore')
    page.context.close()
    return f"lost   {width}x{height} {scheme}: copy top={start['top']}", bad, errors


def run(job):
    mode, url, width, height, scheme, step, shots = job
    with sync_playwright() as p:
        browser = p.chromium.launch(args=CHROME_ARGS)
        try:
            if mode == 'static':
                return check_static(browser, url, width, height, scheme)
            if mode == 'live':
                return check_live(browser, url, width, height, scheme, step, shots)
            if mode == 'lost':
                return check_lost(browser, url, width, height, scheme)
            return check_nogl(browser, url, width, height, scheme)
        finally:
            browser.close()


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument('viewports', nargs='*', default=DEFAULT_VIEWPORTS, help='WxH, repeatable')
    parser.add_argument('--mode', choices=['all', 'static', 'live', 'nogl', 'lost'], default='all')
    parser.add_argument('--dark', action='store_true', help='run in the dark theme')
    parser.add_argument('--step', type=float, default=0.2, help='live scroll step, in viewport heights')
    parser.add_argument('--jobs', type=int, default=4, help='browsers at once, at most 4')
    parser.add_argument('--shots', type=Path, help='write live screenshots to this folder')
    parser.add_argument('--path', default='', help='relative path under website/ to check (e.g. en/)')
    args = parser.parse_args()

    scheme = 'dark' if args.dark else 'light'
    sizes = [tuple(int(n) for n in v.split('x')) for v in args.viewports]
    if args.shots:
        args.shots.mkdir(parents=True, exist_ok=True)

    httpd, base_url = serve(SITE)
    url = base_url + args.path.lstrip('/')
    modes = ['static', 'live'] if args.mode == 'all' else [args.mode]
    jobs = [(m, url, w, h, scheme, args.step, args.shots) for m in modes for w, h in sizes]
    if args.mode == 'all':
        # One viewport is enough: the fallback is the same page everywhere.
        jobs.append(('nogl', url, *sizes[0], scheme, args.step, args.shots))
        jobs += [('lost', url, w, h, scheme, args.step, args.shots) for w, h in sizes]

    failed = False
    try:
        with ThreadPoolExecutor(max(1, min(args.jobs, 4))) as pool:
            for line, bad, errors in pool.map(run, jobs):
                print(line, flush=True)
                for key, value in sorted(bad.items()):
                    print(f'    FAIL {key}: {value}', flush=True)
                for err in errors:
                    print(f'    FAIL {err}', flush=True)
                failed = failed or bool(bad) or bool(errors)
    finally:
        httpd.shutdown()

    print('FAILED' if failed else 'OK')
    return 1 if failed else 0


if __name__ == '__main__':
    sys.exit(main())
