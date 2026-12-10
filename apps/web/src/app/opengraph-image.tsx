import { ImageResponse } from "next/og";
import { readFile } from "node:fs/promises";
import { join } from "node:path";
import marks from "@/lib/brand-marks.json";

export const alt = "Acelera News: Tecnologia do Brasil e do mundo.";
export const size = { width: 1200, height: 630 };
export const contentType = "image/png";

export default async function OpenGraphImage() {
  const [archivo, tektur] = await Promise.all([
    readFile(join(process.cwd(), "node_modules/@fontsource/archivo/files/archivo-latin-900-normal.woff")),
    readFile(join(process.cwd(), "node_modules/@fontsource/tektur/files/tektur-latin-600-normal.woff")),
  ]);
  return new ImageResponse(
    (
      // EXCEPTION to token-fallback/raw-hex: ImageResponse has no browser CSS; fixed export colors mirror the dark brand tokens.
      <div style={{ display: "flex", flexDirection: "column", justifyContent: "space-between", width: "100%", height: "100%", background: "#0b100f", color: "#f1f5ef", padding: 64, fontFamily: "Archivo" }}>
        <div style={{ display: "flex", alignItems: "center", gap: 18, fontSize: 32, fontFamily: "Tektur", fontWeight: 600, color: "#65d8c6" }}><svg width="40" height="40" viewBox="0 0 40 40"><path d={marks["electric-n"]} fill="currentColor" /></svg>acelera news</div>
        <div style={{ display: "flex", fontSize: 78, lineHeight: 1.05, maxWidth: 1000 }}>Tecnologia do Brasil e do mundo.</div>
        <div style={{ display: "flex", fontSize: 24, color: "#a2b2aa" }}>Projeto independente para a comunidade AceleraDev.</div>
      </div>
    ),
    { ...size, fonts: [
      { name: "Archivo", data: archivo.buffer.slice(archivo.byteOffset, archivo.byteOffset + archivo.byteLength) as ArrayBuffer, weight: 900 },
      { name: "Tektur", data: tektur.buffer.slice(tektur.byteOffset, tektur.byteOffset + tektur.byteLength) as ArrayBuffer, weight: 600 },
    ] },
  );
}
