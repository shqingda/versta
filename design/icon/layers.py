#!/usr/bin/env python3
"""Renders the Versta "layers" mark (option P): three Stratum bars as
isometric slabs on a black squircle.

  layers-icon.svg       1024 master, Apple's 824 px squircle grid
  layers-icon-32.svg    32 px, simplified edges
  layers-icon-16.svg    16 px
"""

SLAB = "M-22 0 4-13 26-2 0 11Z"
LEFT = "M-22 0v6L0 17v-6Z"
RIGHT = "M0 11v6l26-13v-6Z"
# top, middle, bottom slab: offset and (top, left, right) face colors
SLABS = [
    ((-4, -16), ("#FFFFFF", "#9CA3AF", "#D1D5DB")),
    ((4, 0), ("#D1D5DB", "#6B7280", "#9CA3AF")),
    ((-4, 16), ("#6B7280", "#374151", "#4B5563")),
]


def slabs(sides: bool) -> str:
    out = []
    for (dx, dy), (top, left, right) in reversed(SLABS):
        g = f'<g transform="translate({dx} {dy})">'
        if sides:
            g += f'<path d="{LEFT}" fill="{left}"/><path d="{RIGHT}" fill="{right}"/>'
        g += f'<path d="{SLAB}" fill="{top}"/></g>'
        out.append(g)
    return "".join(out)


def icon(size: int, view: str, sides: bool = True, shade: bool = True) -> str:
    rim = '<rect x="6.5" y="6.5" width="87" height="87" rx="21.5" fill="none" stroke="#FFFFFF" stroke-opacity=".10"/>' if shade else ""
    return f'''<svg xmlns="http://www.w3.org/2000/svg" width="{size}" height="{size}" viewBox="{view}" fill="none">
  <defs>
    <linearGradient id="bg" x1="6" y1="6" x2="94" y2="94" gradientUnits="userSpaceOnUse">
      <stop offset="0" stop-color="#2A2D35"/><stop offset="1" stop-color="#08090C"/>
    </linearGradient>
  </defs>
  <rect x="6" y="6" width="88" height="88" rx="22" fill="url(#bg)"/>{rim}
  <g transform="translate(50 50)">{slabs(sides)}</g>
</svg>
'''


def main() -> None:
    # 824 of 1024 px for the 88-unit squircle: 109.36 units wide, centred.
    files = {
        "layers-icon.svg": icon(1024, "-4.68 -4.68 109.36 109.36"),
        "layers-icon-32.svg": icon(32, "4 4 92 92", shade=False),
        "layers-icon-16.svg": icon(16, "5 5 90 90", shade=False),
    }
    for name, svg in files.items():
        with open(name, "w") as f:
            f.write(svg)


if __name__ == "__main__":
    main()
