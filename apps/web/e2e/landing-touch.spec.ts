import { expect, test } from "./fixtures";

test("touch tablets keep the paper curve with six decorative strips per sheet", async ({ browser, baseURL, clientAddress }, testInfo) => {
  const context = await browser.newContext({ extraHTTPHeaders: { "X-Forwarded-For": clientAddress }, viewport: { width: 1024, height: 1100 }, hasTouch: true, reducedMotion: "no-preference" });
  try {
    const page = await context.newPage();
    await page.goto(baseURL!);
    expect(await page.evaluate(() => matchMedia("(pointer: coarse)").matches)).toBe(true);
    await page.evaluate(() => document.fonts.ready);
    const root = page.locator(".landing-walkthrough");
    await expect(root).toHaveAttribute("data-paper-book", "");
    await root.evaluate((node) => {
      const track = node.querySelector<HTMLElement>(".paper-track")!;
      const stage = node.querySelector<HTMLElement>(".paper-stage")!;
      const top = parseFloat(node.style.getPropertyValue("--paper-top"));
      scrollTo({ top: track.getBoundingClientRect().top + scrollY - top + (track.offsetHeight - stage.offsetHeight) / 6, behavior: "instant" });
    });
    await expect.poll(() => root.evaluate((node) => ({
      settled: node.hasAttribute("data-paper-settled"),
      turn: Number(node.querySelector<HTMLElement>(".paper-leaf")!.style.getPropertyValue("--turn")),
    }))).toEqual({ settled: true, turn: expect.closeTo(0.5, 2) });
    const curling = root.locator(".paper-leaf[data-curling]");
    await expect(curling).toHaveCount(1);
    await expect(curling.locator(".paper-strip")).toHaveCount(6);
    await expect(curling.locator(".paper-curl")).toHaveAttribute("aria-hidden", "true");
    await expect(root.getByRole("article", { name: /escolha o que acompanhar/i })).toHaveCount(1);
    const position = await page.evaluate(() => scrollY);
    // A locator screenshot can scroll the book and therefore turn its pages.
    await page.screenshot({ path: testInfo.outputPath("touch-curved-half-turn.png") });
    expect(await page.evaluate(() => scrollY)).toBe(position);
    await page.emulateMedia({ reducedMotion: "reduce" });
    await expect(root).not.toHaveAttribute("data-paper-book");
    await expect(root.locator(".paper-curl")).toHaveCount(0);
    await expect(root.locator(".paper-shot")).toHaveCount(3);
  } finally {
    await context.close();
  }
});
