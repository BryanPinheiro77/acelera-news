// Paper titles and abstracts carry inline TeX ("$\ell_1$"). Readers see plain
// Unicode instead; anything without a clear mapping keeps a readable form.

const symbols: Record<string, string> = {
  alpha: "α", beta: "β", gamma: "γ", delta: "δ", epsilon: "ε", varepsilon: "ε", zeta: "ζ", eta: "η", theta: "θ",
  iota: "ι", kappa: "κ", lambda: "λ", mu: "μ", nu: "ν", xi: "ξ", pi: "π", rho: "ρ", sigma: "σ", tau: "τ",
  phi: "φ", varphi: "φ", chi: "χ", psi: "ψ", omega: "ω", Gamma: "Γ", Delta: "Δ", Theta: "Θ", Lambda: "Λ",
  Xi: "Ξ", Pi: "Π", Sigma: "Σ", Phi: "Φ", Psi: "Ψ", Omega: "Ω", ell: "ℓ", infty: "∞", partial: "∂", nabla: "∇",
  leftrightarrow: "↔", rightarrow: "→", to: "→", leftarrow: "←", Rightarrow: "⇒", mid: "|", leq: "≤", le: "≤",
  geq: "≥", ge: "≥", neq: "≠", approx: "≈", times: "×", cdot: "·", in: "∈", sim: "∼", pm: "±", sum: "Σ",
  prod: "Π", log: "log", exp: "exp", ldots: "…", dots: "…", cdots: "⋯", star: "⋆", circ: "∘",
};
const blackboard: Record<string, string> = { N: "ℕ", Z: "ℤ", Q: "ℚ", R: "ℝ", C: "ℂ" };
const superscripts: Record<string, string> = {
  "0": "⁰", "1": "¹", "2": "²", "3": "³", "4": "⁴", "5": "⁵", "6": "⁶", "7": "⁷", "8": "⁸", "9": "⁹",
  "+": "⁺", "-": "⁻", "=": "⁼", "(": "⁽", ")": "⁾", n: "ⁿ", i: "ⁱ", k: "ᵏ", T: "ᵀ", "*": "*",
};
const subscripts: Record<string, string> = {
  "0": "₀", "1": "₁", "2": "₂", "3": "₃", "4": "₄", "5": "₅", "6": "₆", "7": "₇", "8": "₈", "9": "₉",
  "+": "₊", "-": "₋", "=": "₌", "(": "₍", ")": "₎", ".": ".", a: "ₐ", e: "ₑ", o: "ₒ", x: "ₓ", h: "ₕ", k: "ₖ",
  l: "ₗ", m: "ₘ", n: "ₙ", p: "ₚ", s: "ₛ", t: "ₜ", i: "ᵢ", j: "ⱼ", r: "ᵣ", u: "ᵤ", v: "ᵥ",
};

function script(value: string, map: Record<string, string>, marker: string): string {
  const chars = Array.from(value);
  return chars.every((c) => map[c]) ? chars.map((c) => map[c]).join("") : `${marker}${chars.length > 1 ? `(${value})` : value}`;
}

// convert returns null when the math uses anything it cannot render
// faithfully (an unknown macro, a fraction, a radical, nested groups), so the
// caller keeps the original segment rather than lose structure.
function convert(math: string): string | null {
  let unsupported = false;
  let out = math
    .replace(/\\unicode\{x([0-9a-fA-F]{2,6})\}/g, (whole, hex: string) => {
      const point = parseInt(hex, 16);
      if (point > 0x10ffff || (point >= 0xd800 && point <= 0xdfff)) { unsupported = true; return whole; }
      return String.fromCodePoint(point);
    })
    .replace(/\\mathbb\{([A-Z])\}/g, (whole, letter: string) => blackboard[letter] ?? ((unsupported = true), whole))
    .replace(/\\(?:text|mathrm|textbf|mathbf|mathit|textit|operatorname|mathsf|texttt)\{([^{}\\]*)\}/g, "$1")
    .replace(/\\([A-Za-z]+)/g, (whole, name: string) => symbols[name] ?? ((unsupported = true), whole))
    .replace(/\\([,;! ])/g, " ");
  if (unsupported) return null;
  out = out.replace(/\^\{([^{}\\]*)\}|\^([^\s{}\\])/g, (_, group?: string, single?: string) => script(group ?? single ?? "", superscripts, "^"));
  out = out.replace(/_\{([^{}\\]*)\}|_([^\s{}\\])/g, (_, group?: string, single?: string) => script(group ?? single ?? "", subscripts, "_"));
  if (/[{}\\]/.test(out)) return null;
  return out.replace(/\s+/g, " ").trim();
}

// Only segments that look like math convert: "$5 and $10" stays as written.
const inline = /\$([^$\n]{1,120})\$/g;
const mathLike = /[\\^_{}]|^(?=.*[A-Za-z])[A-Za-z0-9=+\-*/().,]{1,12}$/;

export function plainMath(text: string): string {
  if (!text.includes("$")) return text;
  return text.replace(inline, (whole, math: string) => mathLike.test(math) ? convert(math) ?? whole : whole);
}
