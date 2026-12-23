import assert from "node:assert/strict";
import { test } from "node:test";
import { plainMath } from "../src/lib/tex.ts";

test("inline TeX from paper titles reads as plain Unicode", () => {
  for (const [input, want] of [
    ["Clustering rápido de grafos local via difusão $\\ell_1$", "Clustering rápido de grafos local via difusão ℓ₁"],
    ["$\\pi_{0.5}$ policies", "π₀.₅ policies"],
    ["Bounds in $R^3$ and $L^2$", "Bounds in R³ and L²"],
    ["A $(1+\\epsilon)$-approximation", "A (1+ε)-approximation"],
    ["$\\text{ReLU}^k$ networks", "ReLUᵏ networks"],
    ["Fast $k$-means with $p=6/5$", "Fast k-means with p=6/5"],
    ["Self-loops $\\unicode{x2013}$ revisited", "Self-loops – revisited"],
    ["Words $aRc \\mid ba$", "Words aRc | ba"],
    ["Sets in $\\mathbb{R}^d$", "Sets in ℝ^d"],
  ]) assert.equal(plainMath(input), want, input);
});

test("dollar amounts and unmatched signs stay as written", () => {
  for (const text of ["Raised $5 million and $10 million", "Costs $5", "Cost $5-$10", "Between $3.5$ and more", "No math here"]) assert.equal(plainMath(text), text);
});

test("math it cannot render faithfully keeps its original form", () => {
  for (const text of ["Root $\\sqrt{x+1}$", "Ratio $\\frac{1}{2}$", "Space $\\mathcal{H}$", "Nested $x^{a_{1}}$",
    "Paper $\\unicode{xFFFFFF}$", "Surrogate $\\unicode{xD800}$", "Unknown $\\foo$ macro"]) assert.equal(plainMath(text), text, text);
  assert.equal(plainMath("Edge $\\unicode{x10FFFF}$"), "Edge \u{10FFFF}");
});
