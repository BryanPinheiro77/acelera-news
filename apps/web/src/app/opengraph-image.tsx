import { ImageResponse } from "next/og";
import { readFile } from "node:fs/promises";
import { join } from "node:path";
import marks from "@/lib/brand-marks.json";

export const alt = "Acelera News: Tecnologia do Brasil e do mundo.";
export const size = { width: 1200, height: 630 };
export const contentType = "image/png";

// EXCEPTION to token-fallback/raw-hex: ImageResponse cannot read browser CSS; export colors mirror the dark brand palette.
const palette = {
  background: "#0b100f", light: "#153e34", ink: "#f1f5ef",
  accent: "#65d8c6", muted: "#a2b2aa",
};

export default async function OpenGraphImage() {
  const [archivo, tektur, inter, artwork] = await Promise.all([
    readFile(join(process.cwd(), "node_modules/@fontsource/archivo/files/archivo-latin-900-normal.woff")),
    readFile(join(process.cwd(), "node_modules/@fontsource/tektur/files/tektur-latin-600-normal.woff")),
    readFile(join(process.cwd(), "node_modules/@fontsource/inter/files/inter-latin-400-normal.woff")),
    readFile(join(process.cwd(), "public/brand/og-news-stack.png")),
  ]);
  return new ImageResponse(
    (
      <div style={{ display: "flex", position: "relative", width: "100%", height: "100%", overflow: "hidden", backgroundImage: `linear-gradient(110deg, ${palette.background} 35%, ${palette.light} 100%)`, color: palette.ink, fontFamily: "Inter" }}>
        <img alt="" src={`data:image/png;base64,${artwork.toString("base64")}`} width={650} height={550} style={{ position: "absolute", top: 44, right: -14, objectFit: "contain" }} />
        <div style={{ display: "flex", flexDirection: "column", padding: "54px 60px", width: 620 }}>
          <div style={{ display: "flex", alignItems: "center", gap: 16, fontSize: 32, fontFamily: "Tektur", fontWeight: 600, color: palette.accent }}>
            <svg width="38" height="38" viewBox="0 0 40 40"><path d={marks["electric-n"]} fill="currentColor" /></svg>
            acelera news
          </div>
          <div style={{ display: "flex", flexDirection: "column", marginTop: 69, fontFamily: "Archivo", fontWeight: 900, fontSize: 64, lineHeight: 1.06, letterSpacing: "-0.03em" }}>
            <span>Tecnologia do</span>
            <span>Brasil e do</span>
            <span style={{ color: palette.accent }}>mundo.</span>
          </div>
          <div style={{ display: "flex", marginTop: 24, fontSize: 22, color: palette.muted }}>Notícias, pesquisas e lançamentos.</div>
          <div style={{ display: "flex", flexDirection: "column", marginTop: "auto", fontSize: 17, lineHeight: 1.4, color: palette.muted }}>
            <span>Projeto independente para a</span>
            <span>comunidade AceleraDev.</span>
          </div>
        </div>
      </div>
    ),
    { ...size, fonts: [
      { name: "Archivo", data: archivo.buffer.slice(archivo.byteOffset, archivo.byteOffset + archivo.byteLength) as ArrayBuffer, weight: 900 },
      { name: "Tektur", data: tektur.buffer.slice(tektur.byteOffset, tektur.byteOffset + tektur.byteLength) as ArrayBuffer, weight: 600 },
      { name: "Inter", data: inter.buffer.slice(inter.byteOffset, inter.byteOffset + inter.byteLength) as ArrayBuffer, weight: 400 },
    ] },
  );
}
