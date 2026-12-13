import assert from "node:assert/strict";
import { test } from "node:test";
import { browserSession, loopbackOrigin } from "./browser-session.mjs";

// Opt-in local browser checks. Requires Orca and the development preview on 3001.
const origin = loopbackOrigin(process.env.ACELERA_PREVIEW_ORIGIN ?? "http://127.0.0.1:3001");
const { url,browser,evaluate,close } = browserSession(origin,"/feed/preview");
const news = "nav button[aria-controls]:nth-child(1)";
const papers = "nav button[aria-controls]:nth-child(2)";
function reset() {
  browser("goto", "--url", url);
  browser("viewport", "--width", "1440", "--height", "950");
  browser("mouse", "move", "--x", "1400", "--y", "900");
}

try {
  await test("hovering Papers does not move keyboard focus away from News on Escape", () => {
    reset();
    browser("focus", "--selector", news);
    browser("keypress", "--key", "Enter");
    browser("hover", "--selector", papers);
    assert.equal(evaluate(`document.querySelector('${papers}').getAttribute('aria-expanded') === 'true'`), true);
    assert.equal(evaluate(`document.activeElement === document.querySelector('${news}')`), true);
    browser("keypress", "--key", "Escape");
    assert.equal(evaluate(`document.activeElement === document.querySelector('${news}')`), true);
    assert.equal(evaluate("document.querySelector('nav div[id]').hidden"), true);
  });

  await test("touch activations toggle even when desktop hover capability is present", () => {
    reset();
    assert.equal(evaluate("matchMedia('(hover: hover) and (pointer: fine)').matches"), true);
    // Synthetic input-mode regression, not a physical hybrid-device certification.
    const tap = `(() => {
      const trigger = document.querySelector('${news}');
      trigger.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, pointerType: 'touch' }));
      trigger.dispatchEvent(new PointerEvent('click', { bubbles: true, pointerType: 'touch', detail: 1 }));
      return true;
    })()`;
    evaluate(tap);
    browser("wait", "--selector", `${news}[aria-expanded="true"]`);
    evaluate(tap);
    browser("wait", "--selector", `${news}[aria-expanded="false"]`);
    assert.equal(evaluate("document.querySelector('nav div[id]').hidden"), true);
  });
} finally {
  close();
}
