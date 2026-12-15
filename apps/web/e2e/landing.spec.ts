import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import { languageCookie } from "../src/lib/i18n/locales";

declare global {
  interface Window { landingMotionRecords: { target: string; duration: string }[]; landingMotionCanceled: number }
}

const newsURL = "**/api/articles?area=news&limit=3";

test("pending pulse pauses in hidden tabs and resumes only while visible", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "no-preference" });
  let release: (() => void) | undefined;
  const held = new Promise<void>((resolve) => { release = resolve; });
  await page.route(newsURL, async (route) => {
    await held;
    await route.fulfill({ json: { items: [], next_before: null, next_cursor: null, reading_language: "pt-BR" } });
  });
  await page.goto("/");
  const section = page.locator("#latest-news");
  const skeleton = section.locator(".feed-skeleton");
  await expect(skeleton).toBeVisible();
  await section.scrollIntoViewIfNeeded();
  await expect(section).toHaveAttribute("data-landing-visible", "");
  await expect.poll(() => skeleton.evaluate((node) => getComputedStyle(node).animationName)).toBe("landing-loading");
  await page.evaluate(() => {
    Object.defineProperty(document, "visibilityState", { configurable: true, value: "hidden" });
    document.dispatchEvent(new Event("visibilitychange"));
  });
  await expect(page.locator(".landing-page")).toHaveAttribute("data-page-hidden", "");
  await expect.poll(() => skeleton.evaluate((node) => getComputedStyle(node).animationPlayState)).toBe("paused");
  await expect.poll(() => skeleton.evaluate((node) => node.getAnimations()[0]?.playState)).toBe("paused");
  const pausedAt = await skeleton.evaluate((node) => Number(node.getAnimations()[0].currentTime));
  // Check elapsed animation time too: a paused-looking rule must stop the effect.
  await page.waitForTimeout(120);
  expect(await skeleton.evaluate((node) => Number(node.getAnimations()[0].currentTime))).toBe(pausedAt);
  await page.evaluate(() => {
    Reflect.deleteProperty(document, "visibilityState");
    document.dispatchEvent(new Event("visibilitychange"));
  });
  await expect.poll(() => skeleton.evaluate((node) => getComputedStyle(node).animationPlayState)).toBe("running");
  await expect.poll(() => skeleton.evaluate((node) => Number(node.getAnimations()[0].currentTime))).toBeGreaterThan(pausedAt);
  await page.evaluate(() => { document.documentElement.style.scrollBehavior = "auto"; window.scrollTo(0, 0); });
  await expect(section).not.toHaveAttribute("data-landing-visible");
  await expect.poll(() => skeleton.evaluate((node) => node.getAnimations().length)).toBe(0);
  release?.();
  await expect(section).toHaveCount(0);
});

test("cover composes its sheet and whole title lines in a finite sequence", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "no-preference" });
  await page.addInitScript(() => {
    const original = Element.prototype.animate;
    Element.prototype.animate = function (frames, options) {
      const animation = original.call(this, frames, options);
      if (this.matches(".cover-stage, [data-cover-part]")) {
        // Capture the real sequence before load/CI latency can finish it.
        animation.pause();
      }
      return animation;
    };
  });
  await page.goto("/");
  await expect(page.locator(".landing-page")).toHaveAttribute("data-landing-motion", "ready");
  const samples = await page.locator(".cover-stage").evaluate((node) => {
    const animations = node.getAnimations({ subtree: true });
    if (!animations.length || animations.some((animation) => animation.playState !== "paused")) throw new Error("Expected the captured cover sequence to be paused");
    const end = Math.max(...animations.map((animation) => Number(animation.effect?.getComputedTiming().endTime)));
    const frames = [0, end / 2, end].map((time) => {
      for (const animation of animations) animation.currentTime = time;
      return {
        clip: getComputedStyle(node).clipPath,
        titleOffsets: Array.from(node.querySelectorAll('[data-cover-part="title"]')).map((part) => new DOMMatrixReadOnly(getComputedStyle(part).transform).m42),
      };
    });
    for (const animation of animations) animation.currentTime = 0;
    Object.defineProperty(document, "visibilityState", { configurable: true, value: "hidden" });
    document.dispatchEvent(new Event("visibilitychange"));
    const afterHidden = { remaining: node.getAnimations({ subtree: true }).length, clip: getComputedStyle(node).clipPath,
      titleOffsets: Array.from(node.querySelectorAll('[data-cover-part="title"]')).map((part) => new DOMMatrixReadOnly(getComputedStyle(part).transform).m42) };
    Reflect.deleteProperty(document, "visibilityState");
    document.dispatchEvent(new Event("visibilitychange"));
    return { frames, end, afterHidden };
  });
  expect(samples.end).toBeLessThanOrEqual(1200);
  expect(samples.frames[0].clip).not.toBe(samples.frames[1].clip);
  expect(samples.frames[0].titleOffsets.every((offset) => offset > 0)).toBe(true);
  expect(new Set(samples.frames[1].titleOffsets).size).toBe(3);
  expect(samples.frames[2].titleOffsets).toEqual([0, 0, 0]);
  expect(samples.afterHidden).toEqual({ remaining: 0, clip: "none", titleOffsets: [0, 0, 0] });
});

test("walkthrough uses native keyboard selection and stays separate from publications", async ({ page }) => {
  let calls = 0;
  await page.route(newsURL, async (route) => {
    calls++;
    await route.fulfill({ json: { items: [], next_before: null, next_cursor: null, reading_language: "pt-BR" } });
  });
  await page.goto("/");
  await expect(page.locator(".demo-choose")).toBeVisible();
  await expect(page.locator(".walkthrough-screen figcaption")).toHaveText("Demonstração da interface. Conteúdo apenas ilustrativo.");
  await page.locator("#demo-Choose").focus();
  expect(await page.locator('label[for="demo-Choose"]').evaluate((node) => getComputedStyle(node).outlineStyle)).toBe("solid");
  await page.keyboard.press("ArrowDown");
  await expect(page.locator("#demo-Read")).toBeChecked();
  await expect(page.locator(".demo-read")).toBeVisible();
  await expect(page.locator(".demo-choose")).toBeHidden();
  await page.locator('label[for="demo-Context"]').click();
  await expect(page.locator(".demo-context")).toBeVisible();
  await expect(page.locator("#latest-news")).toHaveCount(0);
  expect(calls).toBe(1);
});

test("landing shows three published News items after the project without polling", async ({ page }) => {
  await page.clock.install();
  let calls = 0;
  await page.route(newsURL, async (route) => { calls++; await route.continue(); });
  await page.goto("/");
  const section = page.locator("#latest-news");
  await expect(section.locator(".article-row")).toHaveCount(3);
  await expect(section.getByRole("heading", { level: 3 })).toHaveCount(3);
  await expect(section.getByRole("link", { name: "Ver todas" })).toHaveAttribute("href", "/feed");
  await expect(section.getByText(/Synthetic publication 43/)).toHaveCount(0);
  await expect(section.getByText("Papers", { exact: true })).toHaveCount(0);
  const order = await page.locator("main > section").evaluateAll((nodes) => nodes.map((node) => node.id));
  expect(order.indexOf("latest-news")).toBeGreaterThan(order.indexOf("project"));
  expect(order.indexOf("latest-news")).toBeLessThan(order.indexOf("reading"));
  const first = section.getByRole("heading", { level: 3 }).first().getByRole("link");
  await expect(first).toHaveAttribute("href", /\/articles\/\d+$/);
  await expect(section.locator(".article-source-link").first()).toHaveAttribute("target", "_blank");
  await page.clock.runFor(61000);
  expect(calls).toBe(1);
  const title = await first.innerText();
  await first.click();
  await page.getByRole("button", { name: "Ler original aqui" }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(title);
});

test("landing separates pending, failed and empty results and supports keyboard retry", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "no-preference" });
  let release: (() => void) | undefined;
  const held = new Promise<void>((resolve) => { release = resolve; });
  let calls = 0;
  await page.route(newsURL, async (route) => {
    calls++;
    if (calls === 1) { await held; await route.fulfill({ status: 503, json: { error: "synthetic_failure" } }); }
    else await route.continue();
  });
  await page.goto("/");
  const section = page.locator("#latest-news");
  await expect(section.locator(".feed-skeleton")).toBeVisible();
  await section.scrollIntoViewIfNeeded();
  const skeletonGeometry = await section.locator(".skeleton-row").first().evaluate((node) => { const style = getComputedStyle(node); return [style.borderRadius, style.padding, style.borderTopStyle]; });
  await expect.poll(() => section.locator(".feed-skeleton").evaluate((node) => getComputedStyle(node).animationName)).toBe("landing-loading");
  await page.emulateMedia({ reducedMotion: "reduce" });
  expect(await section.locator(".feed-skeleton").evaluate((node) => getComputedStyle(node).animationName)).toBe("none");
  await section.screenshot({ path: "../../.impeccable/review/killer-loading-desktop.png", animations: "disabled" });
  await page.setViewportSize({ width: 390, height: 844 });
  await section.screenshot({ path: "../../.impeccable/review/killer-loading-mobile.png", animations: "disabled" });
  await page.setViewportSize({ width: 1280, height: 720 });
  release?.();
  const retry = section.getByRole("button", { name: "Tentar novamente" });
  await expect(retry).toBeVisible();
  await retry.focus();
  await page.keyboard.press("Enter");
  await expect(section.locator(".article-row")).toHaveCount(3);
  await expect(section.getByRole("heading", { level: 2 })).toBeFocused();
  expect(await section.locator(".article-row").first().evaluate((node) => { const style = getComputedStyle(node); return [style.borderRadius, style.padding, style.borderTopStyle]; })).toEqual(skeletonGeometry);
  await page.unroute(newsURL);
  await page.route(newsURL, async (route) => route.fulfill({ json: { items: [], next_before: null, next_cursor: null, reading_language: "pt-BR" } }));
  // A restored page must reread instead of keeping a now-withdrawn sample.
  await page.evaluate(() => window.dispatchEvent(new PageTransitionEvent("pageshow", { persisted: true })));
  await expect(section).toHaveCount(0);
  await expect(page.getByRole("link", { name: "Explorar o feed" })).toBeVisible();
});

test("landing preserves language, attribution and bounded layout in all locales", async ({ context, page, baseURL }, testInfo) => {
  await page.emulateMedia({ reducedMotion: "reduce" });
  for (const [locale, label] of [["pt-BR", "Últimas notícias"], ["en", "Latest news"], ["es", "Últimas noticias"]]) {
    await context.addCookies([{ name: languageCookie, value: locale, url: baseURL! }]);
    await page.route(newsURL, async (route) => {
      const response = await route.fetch();
      const document = await response.json();
      expect(document.reading_language).toBe(locale);
      const [first, ...others] = document.items;
      await route.fulfill({ response, json: { ...document, items: [{ ...first, reading: {
        status: "translated", display_language: locale, translation_kind: "machine",
        content: { title: "Fictional translated headline — ".repeat(8), summary: "<script>fictional text only</script> " + "Long fictional summary. ".repeat(30) },
      } }, { ...others[0], summary: "", published_at: null }, others[1]] } });
    });
    await page.goto("/");
    const section = page.getByRole("region", { name: label });
    await expect(section.locator(".article-row")).toHaveCount(3);
    await expect(section.getByRole("heading", { level: 3 }).first()).toHaveAttribute("lang", locale);
    await expect(section.locator(".article-row").first().getByText(/Tradução por IA|AI translation|Traducción por IA/)).toBeVisible();
    await expect(section.locator("script")).toHaveCount(0);
    for (const width of [390, 1000, 1440]) {
      await page.setViewportSize({ width, height: 950 });
      for (const colorScheme of ["light", "dark"] as const) {
        await page.emulateMedia({ colorScheme, reducedMotion: "reduce" });
        await section.scrollIntoViewIfNeeded();
        expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
        for (const step of ["Read", "Context", "Choose"]) {
          await page.locator(`label[for="demo-${step}"]`).click();
          expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
        }
        const columns = await section.locator(".article-list").evaluate((node) => getComputedStyle(node).gridTemplateColumns.split(" ").length);
        expect(columns).toBe(width >= 1150 ? 3 : width >= 900 ? 2 : 1);
        for (const selector of ["h3 a", ".article-summary"]) {
          const bounded = await section.locator(".article-row").first().locator(selector).evaluate((node) => node.getBoundingClientRect().height <= Number.parseFloat(getComputedStyle(node).lineHeight) * 4 + 1);
          expect(bounded).toBe(true);
        }
        if (locale === "pt-BR" && width !== 1000 && testInfo.project.name === "chromium") {
          await page.screenshot({ path: `../../.impeccable/review/landing-${width}-${colorScheme}.png`, fullPage: true, animations: "disabled" });
          await section.screenshot({ path: `../../.impeccable/review/news-${width}-${colorScheme}.png`, animations: "disabled" });
        }
      }
    }
    const results = await new AxeBuilder({ page }).include("main").withTags(["wcag2a", "wcag2aa", "wcag21aa"]).analyze();
    expect(results.violations).toEqual([]);
    await page.unroute(newsURL);
  }
});

test("landing motion stays visible, stops on reduced motion and has focus/hover feedback", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "no-preference" });
  await page.addInitScript(() => {
    const original = Element.prototype.animate;
    const cancel = Animation.prototype.cancel;
    window.landingMotionCanceled = 0;
    Animation.prototype.cancel = function () { window.landingMotionCanceled++; return cancel.call(this); };
    const records: { target: string; duration: string }[] = [];
    Object.defineProperty(window, "landingMotionRecords", { value: records });
    Element.prototype.animate = function (frames, options) {
      records.push({ target: this.matches("[data-hero-reveal]") ? "hero-copy" : this.closest("#reading") ? "reading-content" : this.className, duration: String(typeof options === "number" ? options : options?.duration) });
      return original.call(this, frames, options);
    };
  });
  await page.goto("/");
  await expect(page.locator("#latest-news .article-row")).toHaveCount(3);
  expect(await page.evaluate(() => window.landingMotionRecords.filter((record) => record.target === "hero-copy").length)).toBe(6);
  expect(await page.evaluate(() => window.landingMotionRecords.some((record) => record.target === "cover-stage"))).toBe(true);
  await expect(page.locator(".reading-principles > div").last()).toHaveAttribute("data-reveal-pending", "");
  const poster = page.locator(".editorial-cover");
  await expect.poll(() => poster.evaluate((node) => node.getAnimations().filter((animation) => animation.playState === "running").length)).toBe(0);
  await poster.hover();
  await expect.poll(() => poster.evaluate((node) => new DOMMatrixReadOnly(getComputedStyle(node).transform).m42)).toBeLessThan(-6);
  await page.locator(".reading-section").scrollIntoViewIfNeeded();
  await expect.poll(() => page.evaluate(() => window.landingMotionRecords.some((record) => record.target === "reading-content"))).toBe(true);
  const canceledBefore = await page.evaluate(() => window.landingMotionCanceled);
  await page.emulateMedia({ reducedMotion: "reduce" });
  await expect.poll(() => page.evaluate(() => window.landingMotionCanceled)).toBeGreaterThan(canceledBefore);
  expect(await page.evaluate(() => document.getAnimations().filter((animation) => animation.playState === "running").length)).toBe(0);
  await page.reload();
  await expect(page.locator("#latest-news .article-row")).toHaveCount(3);
  await page.locator(".coverage-list").scrollIntoViewIfNeeded();
  expect(await page.evaluate(() => window.landingMotionRecords.length)).toBe(0);
  const link = page.locator("#latest-news h3 a").first();
  await link.focus();
  await expect(link).toBeFocused();
  const row = page.locator("#latest-news .article-row").first();
  expect(await row.evaluate((node) => getComputedStyle(node).outlineStyle)).toBe("solid");
  await link.hover();
  expect(await link.evaluate((node) => getComputedStyle(node).textDecorationLine)).toContain("underline");
  expect(await page.evaluate(() => document.getAnimations().filter((animation) => animation.playState === "running").length)).toBe(0);
});

test("scroll entrances wait until the block is visibly inside the viewport", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "no-preference" });
  await page.goto("/");
  await expect(page.locator(".landing-page")).toHaveAttribute("data-landing-motion", "ready");
  await expect(page.locator("#latest-news .article-row")).toHaveCount(3);
  const target = page.locator(".reading-principles > div").last();
  await expect(target).toHaveAttribute("data-reveal-pending", "");
  await target.evaluate(async (node) => {
    document.documentElement.style.scrollBehavior = "auto";
    window.scrollTo(0, node.getBoundingClientRect().top + scrollY - innerHeight + 80);
    await new Promise<void>((resolve) => requestAnimationFrame(() => requestAnimationFrame(() => resolve())));
  });
  await expect(target).toHaveAttribute("data-reveal-pending", "");
  await target.evaluate((node) => window.scrollTo(0, node.getBoundingClientRect().top + scrollY - innerHeight + 200));
  await expect(target).not.toHaveAttribute("data-reveal-pending");
  await expect.poll(() => target.evaluate((node) => getComputedStyle(node).opacity)).toBe("1");
  await page.setViewportSize({ width: 390, height: 844 });
  await page.reload();
  const rows = page.locator("#latest-news .article-row");
  await expect(rows).toHaveCount(3);
  await rows.first().scrollIntoViewIfNeeded();
  await expect(rows.first()).not.toHaveAttribute("data-reveal-pending");
  await expect(rows.last()).toHaveAttribute("data-reveal-pending", "");
  await rows.last().scrollIntoViewIfNeeded();
  await expect(rows.last()).not.toHaveAttribute("data-reveal-pending");
});

test("landing stays readable without JavaScript", async ({ browser, baseURL }) => {
  const context = await browser.newContext({ javaScriptEnabled: false });
  const page = await context.newPage();
  await page.goto(baseURL!);
  await expect(page.locator("#hero-title")).toBeVisible();
  await expect(page.locator(".landing-editions")).toBeVisible();
  await expect(page.locator(".editorial-cover")).toBeVisible();
  await expect(page.locator(".landing-editions").getByRole("link", { name: "Notícias" })).toHaveAttribute("href", "/feed");
  await expect(page.locator(".landing-editions").getByRole("link", { name: "Papers" })).toHaveAttribute("href", "/papers");
  await expect(page.locator(".closing-section").getByRole("link", { name: "Começar a ler" })).toHaveAttribute("href", "/feed");
  await page.locator('label[for="demo-Read"]').click();
  await expect(page.locator(".demo-read")).toBeVisible();
  await page.locator('label[for="demo-Context"]').click();
  await expect(page.locator(".demo-context")).toBeVisible();
  await page.locator(".landing-questions details").first().locator("summary").click();
  await expect(page.locator(".landing-questions details").first().locator("p")).toBeVisible();
  expect(await page.locator("[data-reveal-pending]").count()).toBe(0);
  await context.close();
});
