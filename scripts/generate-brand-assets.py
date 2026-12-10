"""Generate portable SVG brand exports from the installed Archivo font files."""

from base64 import b64encode
import json
from pathlib import Path
from shutil import copyfile

ROOT = Path(__file__).resolve().parents[1]
FONT = ROOT / "apps/web/node_modules/@fontsource/archivo"
OUTPUT = ROOT / "apps/web/public/brand"
SHAPES = json.loads((ROOT / "apps/web/src/lib/brand-marks.json").read_text())
MARK = '<path d="' + SHAPES["electric-n"] + '" fill="{color}"/>'


def generate():
    OUTPUT.mkdir(parents=True, exist_ok=True)
    regular = b64encode((FONT / "files/archivo-latin-500-normal.woff2").read_bytes()).decode()
    bold = b64encode((FONT / "files/archivo-latin-800-normal.woff2").read_bytes()).decode()
    for variant, ink, accent in [
        ("dark", "#f1f5ef", "#65d8c6"),
        ("light", "#142d27", "#087d65"),
    ]:
        svg = f'''<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 240 40" role="img" aria-labelledby="title">
<title id="title">Acelera News</title>
<style>@font-face{{font-family:ArchivoLogo;src:url(data:font/woff2;base64,{regular}) format('woff2');font-weight:500}}@font-face{{font-family:ArchivoLogo;src:url(data:font/woff2;base64,{bold}) format('woff2');font-weight:800}}text{{font-family:ArchivoLogo,sans-serif;font-size:26px;letter-spacing:-1px}}</style>
{MARK.format(color=accent)}
<text x="50" y="29" fill="{ink}" font-weight="800">acelera<tspan dx="6" fill="{accent}" font-weight="500">news</tspan></text>
</svg>
'''
        (OUTPUT / f"acelera-news-{variant}.svg").write_text(svg)
    symbol = f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 40 40" role="img" aria-labelledby="title"><title id="title">Acelera News symbol</title>{MARK.format(color="#65d8c6")}</svg>\n'
    (OUTPUT / "acelera-news-symbol.svg").write_text(symbol)
    icon = f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 40 40"><rect width="40" height="40" rx="8" fill="#0b100f"/>{MARK.format(color="#65d8c6")}</svg>\n'
    (ROOT / "apps/web/src/app/icon.svg").write_text(icon)
    copyfile(FONT / "LICENSE", OUTPUT / "Archivo-OFL.txt")

if __name__ == "__main__":
    generate()
