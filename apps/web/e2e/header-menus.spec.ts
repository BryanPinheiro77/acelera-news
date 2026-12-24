import { expect, test } from "./fixtures";

// Issue #214: each header panel anchors to its own button, which is not always
// the rightmost control, so it must stay inside narrow viewports.
for (const width of [320, 390]) {
  for (const path of ["/", "/feed"]) {
    test(`header panels fit a ${width}px viewport on ${path}`, async ({ page }) => {
      await page.setViewportSize({ width, height: 720 });
      await page.goto(path);
      await page.waitForLoadState("networkidle");
      for (const menu of ["language", "theme", "account"]) {
        await page.locator(`.${menu}-menu > summary`).click();
        const panel = page.locator(`.${menu}-menu .header-menu-panel`);
        await expect(panel).toBeVisible();
        await expect.poll(async () => {
          const box = await panel.boundingBox();
          return box !== null && box.x >= 15 && box.x + box.width <= width - 15;
        }, { message: `${menu} panel inside the viewport` }).toBe(true);
        await page.keyboard.press("Escape");
        await expect(panel).toBeHidden();
      }
    });
  }
}

// The controls never cover the brand: below the width where both fit on one
// row, they wrap to their own.
for (const width of [320, 360, 390, 701, 850, 1280]) {
  for (const path of ["/", "/feed"]) {
    test(`header controls leave the brand clear at ${width}px on ${path}`, async ({ page }) => {
      await page.setViewportSize({ width, height: 720 });
      await page.goto(path);
      const logo = (await page.locator(".site-header .wordmark .logo").boundingBox())!;
      const controls = (await page.locator(".site-header .utility-controls").boundingBox())!;
      const overlaps = logo.x < controls.x + controls.width && controls.x < logo.x + logo.width &&
        logo.y < controls.y + controls.height && controls.y < logo.y + logo.height;
      expect(overlaps, JSON.stringify({ logo, controls })).toBe(false);
      for (const x of [logo.x + 4, logo.x + logo.width / 2, logo.x + logo.width - 4]) {
        const insideBrand = await page.evaluate(([px, py]) => Boolean(document.elementFromPoint(px, py)?.closest(".wordmark")), [x, logo.y + logo.height / 2]);
        expect(insideBrand, `brand at x=${x}`).toBe(true);
      }
      expect(controls.x + controls.width).toBeLessThanOrEqual(width);
      expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width);
    });
  }
}
