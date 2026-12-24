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
