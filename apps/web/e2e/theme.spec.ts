import { expect, test } from "@playwright/test";

declare global {
  interface Window {
    themeTransitionCount: number;
    themeTransitionReady: boolean;
    themeTransitionGeometry?: { group: string; transform: string; fit: string; circle: boolean };
  }
}

test("theme reveal keeps landing and feed geometry stable and preserves preferences", async ({ page }) => {
  await page.emulateMedia({ colorScheme: "light", reducedMotion: "no-preference" });
  await page.addInitScript(() => {
    const start = document.startViewTransition.bind(document);
    const animate = Element.prototype.animate;
    Element.prototype.animate = function (frames, options) {
      const animation = animate.call(this, frames, options);
      if (typeof options === "object" && options.pseudoElement === "::view-transition-new(root)") {
        const root = document.documentElement;
        // Capture the actual effect while it exists, before a slow test roundtrip.
        window.themeTransitionGeometry = {
          group: getComputedStyle(root, "::view-transition-group(root)").animationName,
          transform: getComputedStyle(root, "::view-transition-group(root)").transform,
          fit: getComputedStyle(root, "::view-transition-new(root)").objectFit,
          circle: animation.effect instanceof KeyframeEffect && animation.effect.getKeyframes().some((frame) => String(frame.clipPath).startsWith("circle(")),
        };
      }
      return animation;
    };
    window.themeTransitionCount = 0;
    document.startViewTransition = function (update) {
      window.themeTransitionCount++; window.themeTransitionReady = false;
      window.themeTransitionGeometry = undefined;
      const transition = start(update);
      void transition.ready.then(() => { window.themeTransitionReady = true; }).catch(() => {});
      return transition;
    };
  });
  for (const path of ["/", "/feed"]) {
    await page.goto(path);
    await page.evaluate(async () => { await document.fonts.ready; });
    if (path === "/feed") await expect(page.locator(".article-row").first()).toBeVisible();
    await page.locator(".account-menu > summary").click();
    const heading = page.getByRole("heading", { level: 1 }).first();
    const before = await heading.boundingBox();
    const scrollBefore = await page.evaluate(() => scrollY);
    const next = await page.evaluate(() => {
      const preference = document.documentElement.getAttribute("data-theme");
      return preference === "dark" || ((!preference || preference === "system") && matchMedia("(prefers-color-scheme: dark)").matches) ? "light" : "dark";
    });
    await page.locator(`[data-theme-option="${next}"]`).click();
    await page.waitForFunction(() => window.themeTransitionReady);
    const geometry = await page.evaluate(() => window.themeTransitionGeometry);
    expect(geometry).toEqual({ group: "none", transform: "none", fit: "none", circle: true });
    expect(await heading.boundingBox()).toEqual(before);
    expect(await page.evaluate(() => scrollY)).toBe(scrollBefore);
    await expect(page.locator("html")).not.toHaveClass(/theme-reveal-active/);
    expect(await page.evaluate(() => localStorage.getItem("acelera-news-theme"))).toBe(next);
    const calls = await page.evaluate(() => window.themeTransitionCount);
    await page.emulateMedia({ colorScheme: next });
    await page.locator('[data-theme-option="system"]').click();
    await expect(page.locator("html")).toHaveAttribute("data-theme", "system");
    expect(await page.evaluate(() => window.themeTransitionCount)).toBe(calls);
    const background = await page.evaluate(() => getComputedStyle(document.body).backgroundColor);
    await page.emulateMedia({ colorScheme: next === "light" ? "dark" : "light" });
    await expect.poll(() => page.evaluate(() => getComputedStyle(document.body).backgroundColor)).not.toBe(background);
    expect(await page.evaluate(() => window.themeTransitionCount)).toBe(calls);
    await page.evaluate(() => window.dispatchEvent(new StorageEvent("storage", { key: "acelera-news-theme", newValue: "light" })));
    await expect(page.locator("html")).toHaveAttribute("data-theme", "light");
    expect(await page.evaluate(() => window.themeTransitionCount)).toBe(calls);
  }
});

test("theme interruption releases snapshots on resize, hidden tabs, reduction and navigation", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "no-preference" });
  await page.addInitScript(() => {
    const original = Element.prototype.animate;
    Element.prototype.animate = function (frames, options) {
      const animation = original.call(this, frames, options);
      if (typeof options === "object" && options.pseudoElement === "::view-transition-new(root)") animation.pause();
      return animation;
    };
  });
  await page.goto("/");
  await page.locator(".account-menu > summary").click();
  for (const interruption of ["resize", "hidden", "reduce", "navigate"]) {
    if (interruption === "navigate") await page.emulateMedia({ reducedMotion: "no-preference" });
    const next = await page.evaluate(() => {
      const preference = document.documentElement.getAttribute("data-theme");
      return preference === "dark" || ((!preference || preference === "system") && matchMedia("(prefers-color-scheme: dark)").matches) ? "light" : "dark";
    });
    await page.locator(`[data-theme-option="${next}"]`).click();
    await page.waitForFunction(() => document.getAnimations().some((animation) => animation.effect instanceof KeyframeEffect && animation.effect.pseudoElement === "::view-transition-new(root)" && animation.playState === "paused"));
    if (interruption === "resize") await page.setViewportSize({ width: 1400, height: 900 });
    if (interruption === "hidden") await page.evaluate(() => { Object.defineProperty(document, "visibilityState", { configurable: true, value: "hidden" }); document.dispatchEvent(new Event("visibilitychange")); });
    if (interruption === "reduce") await page.emulateMedia({ reducedMotion: "reduce" });
    if (interruption === "navigate") {
      // Initiate client navigation while the test holds the viewport snapshot;
      // scrolling an offscreen link into a frozen snapshot is not meaningful.
      await page.locator('.landing-editions a[href="/feed"]').evaluate((node) => {
        if (node instanceof HTMLAnchorElement) node.click();
      });
      await expect(page).toHaveURL(/\/feed$/);
    }
    await expect(page.locator("html")).not.toHaveClass(/theme-reveal-active/);
    await expect(page.locator("html")).toHaveAttribute("data-theme", next);
    expect(await page.evaluate(() => document.getAnimations().some((animation) => animation.effect instanceof KeyframeEffect && animation.effect.pseudoElement === "::view-transition-new(root)"))).toBe(false);
    if (interruption === "hidden") await page.evaluate(() => { Reflect.deleteProperty(document, "visibilityState"); document.dispatchEvent(new Event("visibilitychange")); });
  }
});

test("theme fallback works without view transitions", async ({ page }) => {
  await page.addInitScript(() => Object.defineProperty(document, "startViewTransition", { value: undefined, configurable: true }));
  await page.goto("/");
  await page.locator(".account-menu > summary").click();
  await page.locator('[data-theme-option="dark"]').click();
  await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
  await expect(page.locator("html")).not.toHaveClass(/theme-reveal-active/);
});
