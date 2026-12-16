import { expect, test } from "@playwright/test";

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
