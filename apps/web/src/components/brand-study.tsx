"use client";

import { useState } from "react";
import { Logo } from "./logo";

export function BrandStudy() {
  const [pixel, setPixel] = useState(false);

  return (
    <div className="brand-study">
      <div className="study-controls">
        <p className="study-selection">Símbolo escolhido: N elétrico.</p>
        <div className="study-options" role="group" aria-label="Fonte da marca">
          <button type="button" aria-pressed={!pixel} onClick={() => setPixel(false)}>Archivo</button>
          <button type="button" aria-pressed={pixel} onClick={() => setPixel(true)}>Jersey 10</button>
        </div>
      </div>
      <div className="brand-artboard" aria-label="Prévia da logo">
        <Logo pixel={pixel} />
      </div>
      <p className="study-note">O N elétrico segue a direção escolhida para a marca. Archivo é a fonte em uso. Jersey 10 permanece como comparação do estilo pixelado. A fonte original da imagem do Discord é desconhecida.</p>
    </div>
  );
}
