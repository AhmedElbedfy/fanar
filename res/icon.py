"""Draws the Fanar icon: a lighthouse whose beam shows the state of the network."""
import os
import struct

import cairosvg  # pip install cairosvg

here = os.path.dirname(os.path.abspath(__file__))
COL = {"green": "#3fd07c", "amber": "#ffc233", "red": "#ff4b3e", "grey": "#b8c7d0"}

def svg(color, small=False):
    # small: fewer, thicker shapes so it still reads at 16 px
    if small:
        body = f'''<path d="M32 21 2 9v24z" fill="{color}"/><path d="M32 21 62 9v24z" fill="{color}"/>
        <rect x="23" y="11" width="18" height="17" rx="2" fill="{color}" stroke="#10283d" stroke-width="4"/>
        <path d="M24 30h16l5 28H19z" fill="#fff"/>'''
    else:
        body = f'''<path d="M32 20 3 10v20z" fill="{color}"/><path d="M32 20 61 10v20z" fill="{color}"/>
        <path d="M24 13.5 32 7l8 6.500z" fill="#fff"/><rect x="25.500" y="13.500" width="13" height="12.500" fill="{color}" stroke="#10283d" stroke-width="2.500"/>
        <rect x="22" y="26" width="20" height="4" rx="1" fill="#fff"/>
        <path d="M25 31.500h14L43 56H21z" fill="#fff"/><path d="m24.200 37 15.500 0 1.100 6.500H23.200z" fill="#10283d"/>'''
    return f'''<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><rect width="64" height="64" rx="14" fill="#10283d"/>{body}</svg>'''

def png(color, n):
    return cairosvg.svg2png(svg(color, n <= 24).encode(), output_width=n, output_height=n)

for c in COL:
    for n in (16, 20, 24, 32, 48, 64):
        open(f"{here}/../internal/tray/icons/{c}-{n}.png", "wb").write(png(COL[c], n))
sizes = (16, 20, 24, 32, 48, 64, 128, 256)
blobs = [png(COL["green"], n) for n in sizes]
out = struct.pack("<HHH", 0, 1, len(sizes)); off = 6 + 16 * len(sizes)
for n, b in zip(sizes, blobs):
    out += struct.pack("<BBBBHHII", n % 256, n % 256, 0, 0, 1, 32, len(b), off); off += len(b)
open(f"{here}/fanar.ico", "wb").write(out + b"".join(blobs))
open(f"{here}/../ui/icon.svg", "w").write(svg(COL["green"]))
