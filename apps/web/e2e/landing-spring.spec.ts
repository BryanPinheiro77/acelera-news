import { expect, test } from "@playwright/test";

test("paper springs settle in wall time when animation frames arrive at 10fps", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.emulateMedia({ reducedMotion: "no-preference" });
  await page.addInitScript(() => {
    let next = 0;
    const frames = new Map<number, number>();
    window.requestAnimationFrame = (callback) => {
      const id = ++next;
      frames.set(id, window.setTimeout(() => {
        frames.delete(id);
        callback(performance.now());
      }, 100));
      return id;
    };
    window.cancelAnimationFrame = (id) => {
      window.clearTimeout(frames.get(id));
      frames.delete(id);
    };
  });
  await page.route("**/api/articles?area=news&limit=3", (route) => route.fulfill({ json: {
    items: [], next_before: null, next_cursor: null, reading_language: "pt-BR",
  } }));
  await page.goto("/");
  await page.evaluate(() => document.fonts.ready);
  const root = page.locator(".landing-walkthrough");
  await expect(root).toHaveAttribute("data-paper-book", "");
  const geometry = await root.evaluate((node) => {
    const track = node.querySelector<HTMLElement>(".paper-track")!;
    const stage = node.querySelector<HTMLElement>(".paper-stage")!;
    const top = parseFloat(node.style.getPropertyValue("--paper-top"));
    return { start: track.getBoundingClientRect().top + scrollY - top, travel: track.offsetHeight - stage.offsetHeight };
  });
  for (const [fraction, turns, timeout] of [[1, [1, 1, 1], 12000], [0.5, [1, 0.5, 0], 4000], [0, [0, 0, 0], 4000]] as const) {
    await page.evaluate((top) => scrollTo({ top, behavior: "instant" }), geometry.start + geometry.travel * fraction);
    // Native scrolling rounds to pixels, so the requested midpoint is approximate.
    const expected = turns.map((turn) => turn === 0.5 ? expect.closeTo(0.5, 2) : turn);
    await expect.poll(() => root.evaluate((node) => ({
      settled: node.hasAttribute("data-paper-settled"),
      turns: Array.from(node.querySelectorAll<HTMLElement>(".paper-leaf"), (leaf) => Number(leaf.style.getPropertyValue("--turn"))),
    })), { timeout }).toEqual({ settled: true, turns: expected });
  }
});
