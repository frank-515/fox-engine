#!/usr/bin/env python3
"""Subset the CJK pixel font down to the characters a game actually draws.

The full Fusion Pixel face is 7.3 MB because it carries ~20k glyphs. A 480x270
game needs ASCII, the 3755 level-1 GB2312 hanzi, and a handful of punctuation:
that is roughly a tenth of the glyphs and a tenth of the bytes.

Usage:
    python3 tools/subset-font.py SRC.ttf DST.ttf [--extra "字表"]

Requires fonttools (pip install fonttools). The output keeps the font's licence
and rename tables, which the OFL requires.
"""
import os
import sys
import argparse
from fontTools import subset


def level1_hanzi() -> str:
    """The 3755 hanzi of GB2312 level 1: bytes 0xB0A1..0xD7F9, both halves 0xA1..0xFE."""
    out = []
    for hi in range(0xB0, 0xD8):
        for lo in range(0xA1, 0xFF):
            try:
                ch = bytes([hi, lo]).decode("gb2312")
            except UnicodeDecodeError:
                continue
            out.append(ch)
    return "".join(out)


def ascii_chars() -> str:
    return "".join(chr(c) for c in range(0x20, 0x7F))


# Punctuation a Chinese UI uses every day. Kept as an explicit list because
# guessing at ranges pulls in thousands of symbols nobody draws.
PUNCT = "，。、；：？！“”‘’（）《》〈〉【】—…·～￥％＋－×÷＝≈°′″"


# scan picks up every character the repository actually contains, so a line of
# Chinese added to a HUD or a doc can never fall outside the subset.
SCAN_EXT = {".go", ".json", ".md", ".tmx", ".txt", ".yaml", ".yml"}


def scan_text(root: str) -> str:
    out = []
    for base, dirs, files in os.walk(root):
        dirs[:] = [d for d in dirs if d not in (".git", "dist", "node_modules")]
        for name in files:
            if os.path.splitext(name)[1].lower() not in SCAN_EXT:
                continue
            try:
                with open(os.path.join(base, name), "r", encoding="utf-8") as f:
                    out.append(f.read())
            except (UnicodeDecodeError, OSError):
                continue
    return "".join(out)


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("src")
    ap.add_argument("dst")
    ap.add_argument("--extra", default="", help="extra characters, e.g. names in a game")
    ap.add_argument("--scan", action="append", default=[], metavar="DIR",
                    help="collect every character used in source, data and docs under DIR")
    args = ap.parse_args()

    text = ascii_chars() + level1_hanzi() + PUNCT + args.extra
    for d in args.scan:
        text += scan_text(d)
    # Deduplicate while keeping the order stable so two runs produce identical bytes.
    text = "".join(dict.fromkeys(text))

    opts = subset.Options()
    opts.layout_features = ["*"]      # keep kerning etc. from the source
    opts.name_IDs = ["*"]             # the OFL requires the name table
    opts.name_legacy = True
    opts.notdef_outline = True        # a missing glyph shows as a box, not nothing
    opts.recalc_bounds = True
    opts.drop_tables = []
    opts.hinting = False              # pixel fonts have no hinting to lose
    opts.desubroutinize = False

    font = subset.load_font(args.src, opts)
    subsetter = subset.Subsetter(options=opts)
    subsetter.populate(text=text)
    subsetter.subset(font)
    subset.save_font(font, args.dst, opts)

    print(f"subset: {len(text)} chars -> {args.dst}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
