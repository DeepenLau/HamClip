# HamClip website

The marketing site: plain static files, native ES modules, no bundler, no npm, no
framework and nothing fetched from a CDN at runtime. Copy the folder onto any
static host and it works, including under a sub-path such as `/HamClip/`.

## Run it locally

It must be served over HTTP, because the browser refuses ES modules on `file://`.

```sh
cd website
python3 -m http.server 8000
# open http://localhost:8000/
```

## Layout

```
index.html         Chinese homepage (marketing site + #pricing + legal footer)
privacy.html       Chinese Privacy Policy
terms.html         Chinese Terms of Service
refund.html        Chinese Refund Policy
app-store/privacy.html     Chinese Privacy Policy of the Mac App Store build. The app and
                   App Store Connect link to it, so it must not mention or link to
                   anything about buying outside the App Store.
en/app-store/privacy.html  The same in English
en/index.html      English homepage sharing the same CSS, JS, images and font
en/privacy.html    English Privacy Policy
en/terms.html      English Terms of Service
en/refund.html     English Refund Policy
css/site.css       Main marketing site stylesheet
css/legal.css      Legal document stylesheet (shares the same palette & dark mode)
js/config.js       Central pricing, support email, download and Creem checkout URLs
js/hamster.js      the app icon's hamster as flat layers; the card backs use it too
js/convoy.js       the flight between screens: the hamster leads, the cards follow
js/hamster-motion.js  its movement: springs for the eyes, head, cheeks and ears
js/sale.js         switches the limited-time sale on and off by date (dates in config.js)
js/content.js      bilingual shortcuts, filters, layout demo copy and UI labels
js/cards.js        the clipboard cards: bilingual content, 2D drawing, and the texture atlas
js/math.js         quaternion and camera helpers
js/screens.js      one entry per <section>: its id, its card formation, how much
                   room its copy may take, and where the hamster is. Add or reorder a section here and in
                   both index.html and en/index.html together, in the same order.
js/layout.js       viewport metrics, text fitting, section tops, the flat fallback,
                   the text boxes the cards dodge, scroll progress
js/dodge.js        projects a card to the screen and keeps it off the copy
js/renderer.js     WebGL2 setup, shaders, the instanced cards and the hamster among
                   them. Knows nothing about the page.
js/theme.js        the dark/light switch (localStorage key `hamclip-theme`)
js/main.js         interaction state, the frame loop, and the wiring
img/               the four card photos and the app icon
fonts/             hamclip-sans.woff2, a subset of Noto Sans SC, with its OFL licence
scripts/           the two checks below
```

Without WebGL2 the scene never starts: the canvas is hidden, the page falls back
to the `flat` layout, and the theme switch, the search filters, the OS switch and
every link keep working. If the browser drops the WebGL context midway, the canvas
is hidden at once and the scene is rebuilt when the context returns. After three
seconds without one, the page switches to the same flat layout. A missing image or font cannot break the page either.

## Colours

Every colour comes from the app icon. Each `<section>` names its ground with
`data-tone` (`blue`, `sky`, `cream`, `night`), and `css/site.css` gives
each tone a light and a dark set. `js/main.js` reads `--bg` and has the scene paint
it behind the cards, so `--bg` must be a six-digit hex. There is no
orange ground: the hamster crosses every section, and its fur is orange.

## Editing the copy

All the prose is in `index.html`; the shortcut table and the search filters are in
`js/content.js`. The font is a subset, so **new characters need a new subset**:

```sh
python3 scripts/subset-font.py --font /path/to/NotoSansSC.ttf
python3 scripts/subset-font.py --check   # fails and lists what is missing
```

`--check` reads every character in `index.html`, `css/` and `js/`, comments
included, so it is deliberately stricter than what the page actually renders. The
key symbols `⇧⌘⌥⌃↩←→` are left out on purpose: they use the system font so they
match the reader's own keyboard.

Noto Sans SC is licensed under the SIL Open Font License 1.1; see
`fonts/OFL.txt`.

## Checking it

```sh
pip install playwright && playwright install chromium
python3 scripts/check-overlap.py            # ~25s, the four shipped viewports
python3 scripts/check-overlap.py --dark
python3 scripts/check-overlap.py 1440x900 --mode live --shots /tmp/shots
```

It serves this folder on a free port and drives it with Chromium. It fails if a
card or the hamster ever covers the copy, if any copy is clipped or runs off the screen, if the
page errors, or if the no-WebGL2 fallback stops working. Three passes:

- **static** — reduced motion, every 4% of a viewport height from top to bottom,
  at three fixed times and pointer positions.
- **live** — real wheel scrolling with the animation running, checked on every
  frame.
- **nogl** — WebGL2 removed before any page script runs.

The checks read the live scene through `js/main.js`, which exports the instance
buffer, the section tops and setters for time and pointer.

## Deploying

The site runs on Cloudflare at <https://hamclip.deepen.dev>, as static assets
with no Worker script. `wrangler.jsonc` holds the domain and `.assetsignore` lists
the files that are not uploaded.

```sh
cd website
npx wrangler deploy
```

## Download & checkout links

`js/config.js` holds `macDownloadUrl`, `testflightUrl`, `creemCheckoutUrl`, and `supportEmail`.
Once you publish a signed macOS `.dmg` release or create a live Creem product checkout link,
update `js/config.js` and redeploy; buttons with `data-mac-download` and `data-creem-buy`
wire up automatically on both `/` and `/en/`.
