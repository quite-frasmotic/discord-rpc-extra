#!/usr/bin/env python3
"""Draws the glyphs that link previews are made of (preview.go), from the fonts in this folder.

preview-points.png   the visualiser's points ".:+*oO@", then the big bang's rays "-|\\/", in
                     30px JetBrains Mono, side by side, each in an 18 by 33 pixel cell (0.6em by
                     1.1em, as on the page) with 4 pixels of room around it, for pictures
video-points.png     the same in 20px, in 12 by 22 pixel cells, for videos
preview-caption.png  "care to listen with me?" in 24px Hactor Italic, with 4 pixels around it

White on black: each pixel is how much of it the glyph covers. Needs Pillow (pip install pillow).
"""
from pathlib import Path

from PIL import Image, ImageDraw, ImageFont

HERE = Path(__file__).parent
PAD = 4

GLYPHS = ".:+*oO@-|\\/"  # as skyGlyphs in preview.go
# Each size's cell is 0.6em by 1.1em of the font, as on the page.
for name, size, cell_w, cell_h in [("preview-points.png", 30, 18, 33), ("video-points.png", 20, 12, 22)]:
    mono = ImageFont.truetype(HERE / "JetBrainsMono-ASCII.woff2", size)
    ascent, descent = mono.getmetrics()
    baseline = (cell_h - ascent - descent) / 2 + ascent  # where CSS puts it in a line 1.1em high
    points = Image.new("L", (len(GLYPHS) * (cell_w + 2 * PAD), cell_h + 2 * PAD))
    draw = ImageDraw.Draw(points)
    for i, point in enumerate(GLYPHS):
        draw.text((i * (cell_w + 2 * PAD) + PAD, PAD + baseline), point, font=mono, fill=255, anchor="ls")
    points.save(HERE / name, optimize=True)

hactor = ImageFont.truetype(HERE / "Hactor-Italic.woff2", 24)
text = "care to listen with me?"
left, top, right, bottom = hactor.getbbox(text, anchor="ls")
caption = Image.new("L", (right - left + 2 * PAD, bottom - top + 2 * PAD))
ImageDraw.Draw(caption).text((PAD - left, PAD - top), text, font=hactor, fill=255, anchor="ls")
caption.save(HERE / "preview-caption.png", optimize=True)
