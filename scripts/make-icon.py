"""Draws the app's icon: a white square with rounded corners, a thin black
border and the letters "sbs" (the tray icon and the program's icon in
Explorer). Writes go/cmd/sbs-server/winres/icon.ico, which the resource
file the Windows program is built with (rsrc_windows_amd64.syso beside
main.go) is made from:

    python3 scripts/make-icon.py
    cd go/cmd/sbs-server && go run github.com/tc-hib/go-winres@v0.3.3 simply \
        --icon winres/icon.ico --manifest gui --arch amd64 --out rsrc

Needs Pillow and the Inter Bold font (fonts-inter). The 16 px size is drawn
pixel by pixel, so it stays sharp in the tray at 100 % scaling; the larger
sizes use the font.
"""
import math
import os
import sys

from PIL import Image, ImageDraw, ImageFont

FONT = "/usr/share/fonts/opentype/inter/Inter-Bold.otf"
OUT = os.path.join(os.path.dirname(__file__), "..", "go", "cmd", "sbs-server", "winres", "icon.ico")
SIZES = [16, 20, 24, 32, 40, 48, 64, 256]
BLACK, WHITE = (0, 0, 0, 255), (255, 255, 255, 255)

# 16 px letters, 3 pixels wide.
S3 = ["###", "#..", "###", "..#", "###"]
B3 = ["#..", "#..", "###", "#.#", "#.#", "#.#", "###"]


def pixel16():
    n, r = 16, 3.0
    im = Image.new("RGBA", (n, n), (0, 0, 0, 0))
    p = im.load()
    for y in range(n):
        for x in range(n):
            cx = min(max(x + .5, r), n - r)
            cy = min(max(y + .5, r), n - r)
            d = math.hypot(x + .5 - cx, y + .5 - cy)
            if d > r:
                continue
            corner = (x + .5 < r or x + .5 > n - r) and (y + .5 < r or y + .5 > n - r)
            inside = d <= r - 1 if corner else (0 < x < n - 1 and 0 < y < n - 1)
            p[x, y] = WHITE if inside else BLACK

    def put(glyph, x0, y0):
        for y, row in enumerate(glyph):
            for x, c in enumerate(row):
                if c == "#":
                    p[x0 + x, y0 + y] = BLACK
    x = (n - 11 + 1) // 2
    put(S3, x, 6)
    put(B3, x + 4, 4)
    put(S3, x + 8, 6)
    return im


def drawn(n):
    s = 8  # drawn 8 times larger, then scaled down
    w = n * s
    im = Image.new("RGBA", (w, w), (0, 0, 0, 0))
    d = ImageDraw.Draw(im)
    bw = (1 if n < 48 else max(2, round(n / 40))) * s
    r = round(n * 0.22) * s
    d.rounded_rectangle([0, 0, w - 1, w - 1], radius=r, fill=BLACK)
    d.rounded_rectangle([bw, bw, w - 1 - bw, w - 1 - bw], radius=max(0, r - bw), fill=WHITE)
    size = int(w * 0.62)
    margin = w * (0.08 if n <= 24 else 0.16)
    while True:
        f = ImageFont.truetype(FONT, size)
        b = d.textbbox((0, 0), "sbs", font=f)
        if b[2] - b[0] <= w - 2 * bw - margin:
            break
        size -= s
    x = (w - (b[2] - b[0])) / 2 - b[0]
    y = (w - (b[3] - b[1])) / 2 - b[1]
    d.text((x, y), "sbs", font=f, fill=BLACK)
    return im.resize((n, n), Image.LANCZOS)


def main():
    imgs = [pixel16() if n == 16 else drawn(n) for n in SIZES]
    out = sys.argv[1] if len(sys.argv) > 1 else OUT
    imgs[-1].save(out, format="ICO", sizes=[(n, n) for n in SIZES], append_images=imgs[:-1])
    print("Wrote " + os.path.normpath(out))


if __name__ == "__main__":
    main()
