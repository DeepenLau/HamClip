#!/usr/bin/env python3
"""Build or verify fonts/hamclip-sans.woff2, the Noto Sans SC subset the site ships.

Build:  subset-font.py --font /path/to/NotoSansSC.ttf
Check:  subset-font.py --check

The subset covers every character in index.html, css/ and js/, plus printable
ASCII. The key symbols below are left out on purpose: they are drawn with the
system font so they match the reader's keyboard.

Needs fontTools (and brotli for woff2): pip install 'fonttools[woff]'
"""

import argparse
import re
import subprocess
import sys
import tempfile
from pathlib import Path

SITE = Path(__file__).resolve().parent.parent
FONT = SITE / 'fonts' / 'hamclip-sans.woff2'

# Deliberately system-font: modifier keys and arrows.
SYSTEM_FONT_CHARS = set('⇧⌘⌥⌃↩←→')


def source_files():
    files = sorted(SITE.glob('*.html'))
    files += sorted((SITE / 'en').glob('*.html'))
    files += sorted((SITE / 'css').glob('*.css'))
    files += sorted((SITE / 'js').glob('*.js'))
    return [f for f in files if f.is_file()]


def site_characters():
    text = ''.join(f.read_text(encoding='utf-8') for f in source_files())
    printable_ascii = set(map(chr, range(32, 127)))
    used = set(re.sub(r'\s', '', text)) | printable_ascii
    return ''.join(sorted(used - SYSTEM_FONT_CHARS))


def build(source_font: Path) -> None:
    chars = site_characters()
    FONT.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory() as tmp:
        char_file = Path(tmp, 'chars.txt')
        char_file.write_text(chars, encoding='utf-8')
        subprocess.run(
            [
                sys.executable, '-m', 'fontTools.subset', str(source_font),
                f'--text-file={char_file}',
                f'--output-file={FONT}',
                '--flavor=woff2',
            ],
            check=True,
        )
    print(f'{FONT.relative_to(SITE)}: {len(chars)} characters, {FONT.stat().st_size / 1024:.0f} KiB')


def check() -> int:
    from fontTools.ttLib import TTFont

    if not FONT.exists():
        print(f'missing {FONT}', file=sys.stderr)
        return 1
    with TTFont(FONT, lazy=True) as font:
        covered = set()
        for table in font['cmap'].tables:
            covered.update(table.cmap)
    missing = [c for c in site_characters() if ord(c) not in covered]
    if missing:
        print('font subset is missing %d character(s): %s' % (len(missing), ' '.join(missing)), file=sys.stderr)
        print('rerun with --font <NotoSansSC.ttf> to rebuild', file=sys.stderr)
        return 1
    print(f'{FONT.relative_to(SITE)} covers all {len(site_characters())} site characters')
    return 0


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument('--font', type=Path, help='source Noto Sans SC .ttf to subset from')
    parser.add_argument('--check', action='store_true', help='verify the committed subset covers the site text')
    args = parser.parse_args()

    if args.check:
        return check()
    if not args.font:
        parser.error('give --font <NotoSansSC.ttf> to build, or --check to verify')
    if not args.font.is_file():
        parser.error(f'no such font: {args.font}')
    build(args.font)
    return 0


if __name__ == '__main__':
    raise SystemExit(main())
