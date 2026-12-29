import { expect, test } from "./fixtures";

for (const width of [320, 390, 650]) {
  test(`mobile newspaper keeps each step compact with decoded images at ${width}px`, async ({ page }, testInfo) => {
    await page.setViewportSize({ width, height: 844 });
    await page.emulateMedia({ reducedMotion: "reduce" });
    await page.goto("/");
    const root = page.locator(".landing-walkthrough");
    await expect(root).not.toHaveAttribute("data-paper-book");
    const stories = root.locator(".paper-left");
    await expect(stories).toHaveCount(3);
    for (const story of await stories.all()) {
      await expect(story.locator(".paper-masthead")).toBeHidden();
      await expect(story.locator(".paper-quote")).toBeHidden();
      expect(await story.evaluate((node) => node.getBoundingClientRect().height)).toBeLessThan(320);
      expect(await story.locator(".paper-body").evaluate((node) => parseFloat(getComputedStyle(node).fontSize))).toBeGreaterThanOrEqual(16);
    }
    for (const image of await root.locator(".paper-shot").all()) {
      await image.scrollIntoViewIfNeeded();
      await expect.poll(() => image.evaluate((node: HTMLImageElement) => node.complete && node.naturalWidth > 0)).toBe(true);
      await expect.poll(() => image.evaluate((node: HTMLImageElement) => node.currentSrc)).toContain("-mobile.jpg");
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    }
    const controls = page.locator(".reading-controls");
    await controls.scrollIntoViewIfNeeded();
    expect(await controls.evaluate((node) => getComputedStyle(node).gridTemplateColumns.split(" ").length)).toBe(1);
    const surface = await page.locator(".reading-section").boundingBox();
    const example = await page.locator(".reading-control-example").boundingBox();
    expect(example!.x).toBeGreaterThanOrEqual(surface!.x);
    expect(example!.x + example!.width).toBeLessThanOrEqual(surface!.x + surface!.width);
    await controls.screenshot({ path: testInfo.outputPath(`reading-controls-${width}.png`) });
  });
}

test("phones turn one pinned page at a time as the reader scrolls down", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.emulateMedia({ reducedMotion: "no-preference" });
  await page.goto("/");
  const root = page.locator(".landing-walkthrough");
  await expect(root).toHaveAttribute("data-paper-flip", "");
  await expect(root).not.toHaveAttribute("data-paper-book");
  const pages = root.locator(".paper-page");
  await expect(pages).toHaveCount(7);
  // Every page is stacked in the same place at the tallest page's height.
  const boxes = await pages.evaluateAll((nodes) => nodes.map((node) => { const box = node.getBoundingClientRect(); return [Math.round(box.top), Math.round(box.height)]; }));
  expect(new Set(boxes.map((box) => box.join())).size).toBe(1);
  expect(boxes[0][1]).toBeLessThanOrEqual(844 - 32);
  const turns = () => pages.evaluateAll((nodes) => nodes.map((node) => Number(node.style.getPropertyValue("--turn") || 0)));
  expect(await turns()).toEqual([0, 0, 0, 0, 0, 0, 0]);
  const pinAt = await page.evaluate(() => scrollY + document.querySelector(".walkthrough-intro")!.getBoundingClientRect().bottom - Number.parseFloat(document.querySelector<HTMLElement>(".landing-walkthrough")!.style.getPropertyValue("--flip-top")));
  // Scrolls jump: the landing scrolls smoothly, and Firefox keeps a smooth
  // scroll going after the paper moves the reader.
  // Halfway through the scroll: the first pages have turned, the rest wait, in order.
  await page.evaluate((y) => scrollTo({ top: y + 0.55 * innerHeight * 3, behavior: "instant" }), pinAt);
  await expect.poll(async () => (await turns()).map((turn) => Math.round(turn))).toEqual([1, 1, 1, 0, 0, 0, 0]);
  const screen = await root.locator(".walkthrough-screen").boundingBox();
  expect(Math.abs(screen!.y - Number.parseFloat(await root.evaluate((node) => node.style.getPropertyValue("--flip-top"))))).toBeLessThan(2);
  // Past the end every page but the last has turned and the paper scrolls on.
  await page.evaluate((y) => scrollTo({ top: y + 0.55 * innerHeight * 6 + 200, behavior: "instant" }), pinAt);
  await expect.poll(async () => (await turns()).map((turn) => Math.round(turn))).toEqual([1, 1, 1, 1, 1, 1, 0]);
  // Once every print has loaded, the paper matches the pages they left.
  await expect.poll(() => root.locator(".paper-page img").evaluateAll((nodes) => nodes.every((node) => (node as HTMLImageElement).complete && (node as HTMLImageElement).naturalWidth > 0))).toBe(true);
  await expect.poll(() => root.evaluate((node) => {
    const all = Array.from(node.querySelectorAll<HTMLElement>(".paper-page"));
    for (const one of all) one.style.minHeight = "0px";
    const height = Math.max(...all.map((one) => one.offsetHeight));
    for (const one of all) one.style.removeProperty("min-height");
    return node.style.getPropertyValue("--flip-height") === height + "px";
  })).toBe(true);
  // Turned pages lie outside the paper without widening the page (landing
  // reveals elsewhere can widen it for a frame, so wait for them).
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  // A phone toolbar showing or hiding changes only the height: the reader stays
  // on the same page and the paper stays pinned.
  await page.evaluate((y) => scrollTo({ top: y + 0.55 * innerHeight * 3, behavior: "instant" }), pinAt);
  await expect.poll(async () => (await turns()).map((turn) => Math.round(turn))).toEqual([1, 1, 1, 0, 0, 0, 0]);
  const before = await page.evaluate(() => scrollY);
  await page.setViewportSize({ width: 390, height: 750 });
  await expect.poll(async () => (await turns()).map((turn) => Math.round(turn))).toEqual([1, 1, 1, 0, 0, 0, 0]);
  expect(Math.abs((await page.evaluate(() => scrollY)) - before)).toBeLessThan(2);
  const pinned = await root.locator(".walkthrough-screen").boundingBox();
  expect(pinned!.y).toBeGreaterThanOrEqual(0);
  expect(pinned!.y + pinned!.height).toBeLessThanOrEqual(750);
  await page.setViewportSize({ width: 390, height: 844 });
  await expect.poll(async () => (await turns()).map((turn) => Math.round(turn))).toEqual([1, 1, 1, 0, 0, 0, 0]);
  // Mid-turn, re-centring the paper for a new height must not move the page.
  await page.evaluate((y) => scrollTo({ top: y + 0.55 * innerHeight * 2.6, behavior: "instant" }), pinAt);
  await page.waitForTimeout(2000);
  expect((await turns())[2]).toBeGreaterThan(0.55);
  expect((await turns())[2]).toBeLessThan(0.95);
  const partial = (await turns())[2];
  await page.setViewportSize({ width: 390, height: 750 });
  await page.waitForTimeout(1500);
  expect(Math.abs((await turns())[2] - partial)).toBeLessThan(0.02);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.evaluate((y) => scrollTo({ top: y + 0.55 * innerHeight * 3, behavior: "instant" }), pinAt);
  await expect.poll(async () => (await turns()).map((turn) => Math.round(turn))).toEqual([1, 1, 1, 0, 0, 0, 0]);
  // Switching to stacked pages (too short a screen, or reduced motion) and
  // back keeps the reader on the same page.
  for (const leave of [() => page.setViewportSize({ width: 390, height: 480 }), () => page.emulateMedia({ reducedMotion: "reduce" })]) {
    await leave();
    await expect(root).not.toHaveAttribute("data-paper-flip");
    await expect.poll(() => pages.nth(3).evaluate((node) => Math.abs(node.getBoundingClientRect().top - 16) < 2)).toBe(true);
    await page.setViewportSize({ width: 390, height: 844 });
    await page.emulateMedia({ reducedMotion: "no-preference" });
    await expect(root).toHaveAttribute("data-paper-flip", "");
    await expect.poll(async () => (await turns()).map((turn) => Math.round(turn))).toEqual([1, 1, 1, 0, 0, 0, 0]);
  }
  // Back to the top turns the pages back.
  await page.evaluate((y) => scrollTo({ top: y - 200, behavior: "instant" }), pinAt);
  await expect.poll(async () => (await turns()).every((turn) => turn < 0.01)).toBe(true);
});

test("phones keep stacked pages with reduced motion, without JavaScript and above 700px", async ({ browser, baseURL, clientAddress }) => {
  const reduced = await browser.newContext({ extraHTTPHeaders: { "X-Forwarded-For": clientAddress }, viewport: { width: 390, height: 844 }, reducedMotion: "reduce" });
  const still = await reduced.newPage();
  await still.goto(baseURL!);
  await expect(still.locator(".landing-walkthrough")).toHaveAttribute("data-paper-motion", "ready");
  await expect(still.locator(".landing-walkthrough")).not.toHaveAttribute("data-paper-flip");
  await reduced.close();
  const noScript = await browser.newContext({ extraHTTPHeaders: { "X-Forwarded-For": clientAddress }, viewport: { width: 390, height: 844 }, javaScriptEnabled: false });
  const plain = await noScript.newPage();
  await plain.goto(baseURL!);
  await expect(plain.locator(".landing-walkthrough")).not.toHaveAttribute("data-paper-flip");
  expect(await plain.locator(".paper-page").evaluateAll((nodes) => nodes.every((node) => getComputedStyle(node).position !== "absolute"))).toBe(true);
  await noScript.close();
  const wide = await browser.newContext({ extraHTTPHeaders: { "X-Forwarded-For": clientAddress }, viewport: { width: 701, height: 844 }, reducedMotion: "no-preference" });
  const tablet = await wide.newPage();
  await tablet.goto(baseURL!);
  await expect(tablet.locator(".landing-walkthrough")).toHaveAttribute("data-paper-motion", "ready");
  await expect(tablet.locator(".landing-walkthrough")).not.toHaveAttribute("data-paper-flip");
  await wide.close();
});

test("phones never widen the page while side panels slide in", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.emulateMedia({ reducedMotion: "no-preference" });
  await page.goto("/");
  await expect(page.locator(".landing-page")).toHaveAttribute("data-landing-motion", "ready");
  const widest = await page.evaluate(async () => {
    let widest = 0;
    for (const selector of [".why-solution", ".landing-direction dl > div:last-child"]) {
      document.querySelector(selector)!.scrollIntoView({ block: "center" });
      const start = performance.now();
      while (performance.now() - start < 1500) {
        await new Promise((resolve) => requestAnimationFrame(resolve));
        widest = Math.max(widest, document.documentElement.scrollWidth);
      }
    }
    return widest;
  });
  expect(widest).toBeLessThanOrEqual(390);
});
