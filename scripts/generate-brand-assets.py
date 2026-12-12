"""Generate portable SVG brand exports from the installed Tektur font files."""

from base64 import b64encode
import json
from pathlib import Path
from shutil import copyfile

ROOT = Path(__file__).resolve().parents[1]
FONT = ROOT / "apps/web/node_modules/@fontsource/tektur"
OUTPUT = ROOT / "apps/web/public/brand"
SHAPES = json.loads((ROOT / "apps/web/src/lib/brand-marks.json").read_text())
MARK = '<path d="' + SHAPES["electric-n"] + '" fill="{color}"/>'


def generate():
    OUTPUT.mkdir(parents=True, exist_ok=True)
    font = b64encode((FONT / "files/tektur-latin-600-normal.woff2").read_bytes()).decode()
    for variant, ink, accent in [
        ("dark", "#f1f5ef", "#65d8c6"),
        ("light", "#142d27", "#087d65"),
    ]:
        svg = f'''<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 240 40" role="img" aria-labelledby="title">
<title id="title">Acelera News</title>
<style>@font-face{{font-family:TekturLogo;src:url(data:font/woff2;base64,{font}) format('woff2');font-weight:600}}text{{font-family:TekturLogo,sans-serif;font-size:26px;letter-spacing:-0.65px}}</style>
{MARK.format(color=accent)}
<text x="50" y="29" fill="{ink}" font-weight="600">acelera<tspan dx="6" fill="{accent}">news</tspan></text>
</svg>
'''
        (OUTPUT / f"acelera-news-{variant}.svg").write_text(svg)
    symbol = f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 40 40" role="img" aria-labelledby="title"><title id="title">Acelera News symbol</title>{MARK.format(color="#65d8c6")}</svg>\n'
    (OUTPUT / "acelera-news-symbol.svg").write_text(symbol)
    icon = f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><rect width="64" height="64" rx="14" fill="#0b100f"/><g transform="translate(8 8) scale(1.2)">{MARK.format(color="#65d8c6")}</g></svg>\n'
    (ROOT / "apps/web/src/app/icon.svg").write_text(icon)
    copyfile(FONT / "LICENSE", OUTPUT / "Tektur-OFL.txt")

if __name__ == "__main__":
    generate()
