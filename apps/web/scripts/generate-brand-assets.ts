// Generate portable SVG brand exports from the installed Tektur font files.
import { copyFile, mkdir, readFile, writeFile } from "node:fs/promises";

const fontRoot = new URL("../node_modules/@fontsource/tektur/", import.meta.url);
const output = new URL("../public/brand/", import.meta.url);
const shapes: unknown = JSON.parse(await readFile(new URL("../src/lib/brand-marks.json", import.meta.url), "utf8"));
if (!shapes || typeof shapes !== "object" || !("electric-n" in shapes) || typeof shapes["electric-n"] !== "string") {
  throw new Error("Missing electric-N path in brand-marks.json");
}
const path = shapes["electric-n"];
const mark = (color: string) => `<path d="${path}" fill="${color}"/>`;

await mkdir(output, { recursive: true });
const font = (await readFile(new URL("files/tektur-latin-600-normal.woff2", fontRoot))).toString("base64");
for (const [variant, ink, accent] of [
  ["dark", "#f1f5ef", "#65d8c6"],
  ["light", "#142d27", "#087d65"],
]) {
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 240 40" role="img" aria-labelledby="title">
<title id="title">Acelera News</title>
<style>@font-face{font-family:TekturLogo;src:url(data:font/woff2;base64,${font}) format('woff2');font-weight:600}text{font-family:TekturLogo,sans-serif;font-size:26px;letter-spacing:-0.65px}</style>
${mark(accent)}
<text x="50" y="29" fill="${ink}" font-weight="600">acelera<tspan dx="6" fill="${accent}">news</tspan></text>
</svg>
`;
  await writeFile(new URL(`acelera-news-${variant}.svg`, output), svg);
}
const symbol = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 40 40" role="img" aria-labelledby="title"><title id="title">Acelera News symbol</title>${mark("#65d8c6")}</svg>\n`;
await writeFile(new URL("acelera-news-symbol.svg", output), symbol);
const icon = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><rect width="64" height="64" rx="14" fill="#0b100f"/><g transform="translate(8 8) scale(1.2)">${mark("#65d8c6")}</g></svg>\n`;
await writeFile(new URL("../src/app/icon.svg", import.meta.url), icon);
await copyFile(new URL("LICENSE", fontRoot), new URL("Tektur-OFL.txt", output));
