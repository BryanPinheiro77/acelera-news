import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { test } from "node:test";

// Opt-in local browser checks. Requires Orca and the development preview on 3001.
const cli = process.env.ACELERA_ORCA_CLI ?? process.env.ORCA_CLI_COMMAND ??
  (process.platform === "linux" ? "orca-ide" : "orca");
const url = "http://127.0.0.1:3001/feed/preview";
function command(...args) {
  const response = JSON.parse(execFileSync(cli, [...args, "--json"], { encoding: "utf8" }));
  assert.equal(response.ok, true, JSON.stringify(response.error));
  return response.result;
}
const page = command("tab", "create", "--url", url).browserPageId;
function browser(...args) { return command(...args, "--page", page); }
function evaluate(expression) { return JSON.parse(browser("eval", "--expression", expression).result); }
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
  command("tab", "close", "--page", page);
}
