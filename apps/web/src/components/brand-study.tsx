"use client";

import { useState } from "react";
import { Logo } from "./logo";
import { useI18n } from "./i18n-provider";

export function BrandStudy() {
  const { messages: m } = useI18n();
  const [pixel, setPixel] = useState(false);

  return (
    <div className="brand-study">
      <div className="study-controls">
        <p className="study-selection">{m.brandSymbol}</p>
        <div className="study-options" role="group" aria-label={m.brandFont}>
          <button type="button" aria-pressed={!pixel} onClick={() => setPixel(false)}>Tektur</button>
          <button type="button" aria-pressed={pixel} onClick={() => setPixel(true)}>Jersey 10</button>
        </div>
      </div>
      <div className="brand-artboard" aria-label={m.brandPreview}>
        <Logo pixel={pixel} />
      </div>
      <p className="study-note">{m.brandNote}</p>
    </div>
  );
}
