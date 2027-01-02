#!/usr/bin/env python3
"""Versta's three forward cuts, on the macOS icon grid."""

# Left edge at the top, width. The 18° angle matches the live status mark.
CUTS = [(34, 8), (48, 10), (64, 12)]


def cuts(detail: bool) -> str:
    out = []
    for i, (x, width) in enumerate(CUTS):
        fill = f"url(#face{i})" if detail else "#FFFFFF"
        out.append(f'<path fill="{fill}" d="M{x} 32h{width}l-11.7 36h-{width}Z"/>')
        if detail:
            out.append(f'<path fill="#FFFFFF" opacity=".38" d="M{x} 32h{width}l-.3 1h-{width}Z"/>')
    return "".join(out)


def icon(size: int, view: str, detail: bool = True) -> str:
    rim = '<rect x="6.5" y="6.5" width="87" height="87" rx="21.5" fill="none" stroke="#FFFFFF" stroke-opacity=".10"/>' if detail else ""
    faces = ""
    if detail:
        for i, (start, end) in enumerate([("#DDE0E6", "#92969F"), ("#F8F9FC", "#BFC2CB"), ("#FFFFFF", "#E9ECF2")]):
            faces += f'<linearGradient id="face{i}" x1="0" y1="0" x2=".3" y2="1"><stop stop-color="{start}"/><stop offset="1" stop-color="{end}"/></linearGradient>'
    return f'''<svg xmlns="http://www.w3.org/2000/svg" width="{size}" height="{size}" viewBox="{view}" fill="none">
  <defs>
    <linearGradient id="bg" x1="6" y1="6" x2="94" y2="94" gradientUnits="userSpaceOnUse">
      <stop offset="0" stop-color="#2A2D35"/><stop offset="1" stop-color="#08090C"/>
    </linearGradient>
{faces}
  </defs>
  <rect x="6" y="6" width="88" height="88" rx="22" fill="url(#bg)"/>{rim}
  {cuts(detail)}
</svg>
'''


def main() -> None:
    # 824 of 1024 px for the 88-unit squircle, centred.
    files = {
        "layers-icon.svg": icon(1024, "-4.68 -4.68 109.36 109.36"),
        "layers-icon-32.svg": icon(32, "4 4 92 92", detail=False),
        "layers-icon-16.svg": icon(16, "5 5 90 90", detail=False),
    }
    for name, svg in files.items():
        with open(name, "w") as f:
            f.write(svg)


if __name__ == "__main__":
    main()
