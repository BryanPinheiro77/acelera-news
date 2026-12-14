import assert from "node:assert/strict";
import { test } from "node:test";
import { browserSession, loopbackOrigin } from "./browser-session.ts";

// Fictional development preview only; never queries Go, publishers or models.
const origin = loopbackOrigin(process.env.ACELERA_RESEARCH_ORIGIN ?? "http://127.0.0.1:3003");
const { browser, evaluate, close } = browserSession(origin, "/feed/preview/97");
function text(expression: string): string {
  const value = evaluate(expression);
  assert.ok(typeof value === "string");
  return value;
}
try {
  await test("original abstract is readable and disappears for the short-summary demonstration translation", () => {
    browser("wait", "--selector", ".reading-article");
    assert.match(text("document.querySelector('main').textContent"), /Exemplo fictício|Fictional example|Ejemplo ficticio/);
    browser("click", "--selector", ".article-language summary");
    browser("click", "--selector", ".article-language-options button:nth-child(2)");
    assert.match(text("document.querySelector('.reading-prose').textContent"), /Este abstract é fictício/);
    assert.equal(evaluate("document.querySelectorAll('.reading-prose p').length"), 3);
    browser("click", "--selector", ".article-language summary");
    browser("click", "--selector", ".article-language-options button:nth-child(4)");
    assert.equal(evaluate("document.querySelector('.reading-prose').lang"), "en");
    assert.equal(evaluate("!!document.querySelector('[aria-label=\"Dados da pesquisa\"]')"), false);
    assert.doesNotMatch(text("document.querySelector('.reading-prose').textContent"), /Este abstract é fictício/);
    browser("click", "--selector", ".article-language summary");
    browser("click", "--selector", ".article-language-options button:nth-child(2)");
    assert.match(text("document.querySelector('.reading-prose').textContent"), /Este abstract é fictício/);
  });
  await test("original research retains the existing reader layout in both themes and viewport sizes", () => {
    for (const width of [1440, 390]) {
      browser("viewport", "--width", String(width), "--height", "950");
      for (const theme of ["Claro", "Escuro"]) {
        if (!evaluate("document.querySelector('.account-menu').open")) browser("click", "--selector", ".account-menu > summary");
        browser("click", "--selector", `button[aria-label="Tema: ${theme}"]`);
        const geometry = evaluate("({width:document.documentElement.clientWidth,scroll:document.documentElement.scrollWidth,measure:document.querySelector('.reading-main').getBoundingClientRect().width})");
        assert.ok(geometry && typeof geometry === "object" && "scroll" in geometry && "width" in geometry && "measure" in geometry);
        assert.ok(typeof geometry.scroll === "number" && typeof geometry.width === "number" && typeof geometry.measure === "number");
        assert.ok(geometry.scroll <= geometry.width);
        assert.ok(geometry.measure <= 720);
      }
    }
  });
} finally { close(); }
