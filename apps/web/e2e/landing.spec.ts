import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "./fixtures";
import type { Locator, Page } from "@playwright/test";
import { languageCookie } from "../src/lib/i18n/locales";

declare global {
  interface Window { landingMotionRecords: { target: string; duration: string }[]; landingMotionCanceled: number }
}

const newsURL = "**/api/articles?area=news&limit=3";

// Scrolls so the block's top sits `offset` px above the viewport bottom
// (negative: below it). Blocks stop waiting 200 ms after scrolling stops, so
// callers pause the page clock (pauseClock) before asserting a waiting block
// and advance it explicitly; while paused, only scrolling changes the state.
async function scrollEdge(target: Locator, offset: number) {
  await target.evaluate(async (node, by) => {
    document.documentElement.style.scrollBehavior = "auto";
    scrollTo(0, node.getBoundingClientRect().top + scrollY - innerHeight + by);
    // Let intersection observers see the new position before asserting a state
    // that must hold (frames would never arrive on a paused clock).
    await new Promise<void>((resolve) => { const probe = new IntersectionObserver(() => { probe.disconnect(); resolve(); }); probe.observe(node); });
  }, offset);
}

// Pausing jumps the page clock ahead, firing due timers, then holds it. The
// margin keeps the target in the future despite the round trip.
async function pauseClock(page: Page) {
  await page.clock.pauseAt(await page.evaluate(() => Date.now() + 5000));
}

// Readers scroll; a jump skips the approach that makes a block wait for its entrance.
// Steps wait for intersection observers rather than frames, so this also works
// with the page clock paused (pauseClock), which keeps a slow runner's pauses
// between steps from counting as the reader stopping.
async function scrollGradually(page: Page, y: number) {
  await page.evaluate(async (to) => {
    document.documentElement.style.scrollBehavior = "auto";
    const frames = () => new Promise<void>((resolve) => { const probe = new IntersectionObserver(() => { probe.disconnect(); resolve(); }); probe.observe(document.body); });
    for (let step = 0; step < 200 && Math.abs(to - scrollY) > 150; step++) {
      const before = scrollY;
      scrollBy(0, Math.sign(to - scrollY) * 150);
      await frames();
      if (scrollY === before) break;
    }
    scrollTo(0, to);
    await frames();
  }, y);
}

test("initial tiny viewport reveals on-screen text instead of retaining pending opacity", async ({ page }) => {
  await page.setViewportSize({ width: 1195, height: 220 });
  await page.emulateMedia({ reducedMotion: "no-preference" });
  await page.route(newsURL, (route) => route.fulfill({ json: { items: [], next_before: null, next_cursor: null, reading_language: "pt-BR" } }));
  await page.goto("/");
  await expect(page.locator(".landing-page")).toHaveAttribute("data-landing-motion", "ready");
  const text = page.locator(".project-premise");
  await text.evaluate((node) => { document.documentElement.style.scrollBehavior = "auto"; node.scrollIntoView(); });
  await expect(text).not.toHaveAttribute("data-reveal-pending");
  await expect.poll(() => text.evaluate((node) => getComputedStyle(node).opacity)).toBe("1");
  const rect = await text.boundingBox();
  // scrollIntoView rounds scroll offsets while line boxes remain fractional.
  expect(rect!.y).toBeGreaterThanOrEqual(-1);
  expect(rect!.y + rect!.height).toBeLessThanOrEqual(221);
});

test("shrinking pending content to a tiny viewport releases it and restores normal inset behavior", async ({ page }) => {
  await page.setViewportSize({ width: 1195, height: 800 });
  await page.emulateMedia({ reducedMotion: "no-preference" });
  await page.route(newsURL, (route) => route.fulfill({ json: { items: [], next_before: null, next_cursor: null, reading_language: "pt-BR" } }));
  await page.clock.install();
  await page.goto("/");
  await expect(page.locator(".landing-page")).toHaveAttribute("data-landing-motion", "ready");
  const text = page.locator(".project-premise");
  await pauseClock(page);
  await scrollEdge(text, -100);
  await expect(text).toHaveAttribute("data-reveal-pending", "");
  await page.clock.resume();
  await text.evaluate((node) => { document.documentElement.style.scrollBehavior = "auto"; node.scrollIntoView(); });
  await page.setViewportSize({ width: 1195, height: 220 });
  await page.evaluate(() => new Promise<void>((resolve) => requestAnimationFrame(() => requestAnimationFrame(() => resolve()))));
  await expect(text).not.toHaveAttribute("data-reveal-pending");
  await expect.poll(() => text.evaluate((node) => getComputedStyle(node).opacity)).toBe("1");
  await page.setViewportSize({ width: 1195, height: 800 });
  await page.evaluate(() => new Promise<void>((resolve) => requestAnimationFrame(() => requestAnimationFrame(() => resolve()))));
  await expect(text).not.toHaveAttribute("data-reveal-pending");
  expect(await text.evaluate((node) => getComputedStyle(node).opacity)).toBe("1");
  const next = page.locator(".landing-direction dl > div").last();
  // Content out of reach stays visible; it waits only once scrolled within reach.
  await expect(next).not.toHaveAttribute("data-reveal-pending");
  await pauseClock(page);
  await scrollEdge(next, -100);
  await expect(next).toHaveAttribute("data-reveal-pending", "");
  await scrollEdge(next, 80);
  await expect(next).toHaveAttribute("data-reveal-pending", "");
  await scrollEdge(next, 200);
  await expect(next).not.toHaveAttribute("data-reveal-pending");
  await page.clock.resume();
});

test("folded newspaper opens from its front page and turns its sheets with spring physics in both directions", async ({ page }, testInfo) => {
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.emulateMedia({ reducedMotion: "no-preference" });
  await page.goto("/");
  const root = page.locator(".landing-walkthrough");
  await expect(root).toHaveAttribute("data-paper-book", "");
  const geometry = await root.evaluate((node) => {
    document.documentElement.style.scrollBehavior = "auto";
    const track = node.querySelector<HTMLElement>(".paper-track")!;
    const stage = node.querySelector<HTMLElement>(".paper-stage")!;
    const top = Number.parseFloat(node.style.getPropertyValue("--paper-top"));
    return { start: track.getBoundingClientRect().top + scrollY - top, travel: track.offsetHeight - stage.offsetHeight, top };
  });
  const sample = async (fraction: number) => {
    await page.evaluate((y) => scrollTo(0, y), geometry.start + geometry.travel * fraction);
    // The spring settles each sheet on its own after the scroll stops.
    await expect(root).not.toHaveAttribute("data-paper-settled", "", { timeout: 1000 }).catch(() => undefined);
    await expect(root).toHaveAttribute("data-paper-settled", "", { timeout: 5000 });
    return root.evaluate((node) => ({
      turns: Array.from(node.querySelectorAll<HTMLElement>(".paper-leaf")).map((leaf) => Number(leaf.style.getPropertyValue("--turn"))),
      curling: node.querySelectorAll(".paper-leaf[data-curling]").length,
      stageTop: node.querySelector(".paper-stage")!.getBoundingClientRect().top,
    }));
  };
  const closed = await sample(0);
  expect(closed.turns).toEqual([0, 0, 0]);
  expect(closed.curling).toBe(0);
  const opening = await sample(1 / 6);
  expect(opening.turns[0]).toBeGreaterThan(0.2); expect(opening.turns[0]).toBeLessThan(0.8);
  expect(opening.curling).toBe(1);
  // A stopped half-turn must not remove the only semantic story while its
  // decorative bending copies remain hidden from assistive technology.
  await expect(root.getByRole("article", { name: /escolha o que acompanhar/i })).toHaveCount(1);
  expect(await root.ariaSnapshot()).toContain("Entre por Notícias ou Papers");
  expect((await sample(1 / 3)).turns).toEqual([1, 0, 0]);
  const faces = await root.locator(".paper-leaf").evaluateAll((leaves) => leaves.map((leaf) => ({
    front: getComputedStyle(leaf.querySelector(":scope > .paper-right")!).opacity,
    back: getComputedStyle(leaf.querySelector(":scope > .paper-left")!).opacity,
  })));
  expect(faces).toEqual([{ front: "0", back: "1" }, { front: "1", back: "0" }, { front: "1", back: "0" }]);
  await expect.poll(() => root.locator(".paper-leaf").nth(1).locator(":scope > .paper-right .paper-shot").evaluate((node: HTMLImageElement) => node.complete && node.naturalWidth > 0)).toBe(true);
  await root.locator(".paper-book").screenshot({ path: testInfo.outputPath("settled-first-spread.png") });
  expect((await sample(2 / 3)).turns).toEqual([1, 1, 0]);
  const end = await sample(1);
  expect(end.turns).toEqual([1, 1, 1]);
  expect(end.curling).toBe(0);
  // Scrolling back turns the sheets back, pinned throughout the travel.
  const back = await sample(0.5);
  expect(back.turns[0]).toBe(1); expect(back.turns[1]).toBeGreaterThan(0.2); expect(back.turns[1]).toBeLessThan(0.8); expect(back.turns[2]).toBe(0);
  expect(Math.abs(back.stageTop - geometry.top)).toBeLessThanOrEqual(2);
  expect((await sample(0)).turns).toEqual([0, 0, 0]);
  // Bending copies are decorative: hidden from assistive technology, no duplicate ids.
  await expect(page.locator(".paper-curl")).toHaveCount(3);
  expect(await page.locator(".paper-curl").evaluateAll((curls) => curls.every((curl) => curl.getAttribute("aria-hidden") === "true" && curl.querySelector("[id]") === null))).toBe(true);
  // Every page's print fits inside the sheet.
  expect(await page.locator(".paper-book > .paper-page, .paper-leaf > .paper-page").evaluateAll((pages) => pages.every((node) => node.scrollHeight <= node.clientHeight))).toBe(true);
  // Prints shrink to fit their page instead of being cropped.
  for (const print of await page.locator(":is(.paper-book, .paper-leaf) > .paper-page .paper-shot").all()) {
    await expect.poll(() => print.evaluate((node: HTMLImageElement) => node.complete && node.naturalWidth > 0)).toBe(true);
    const fit = await print.evaluate((node: HTMLImageElement) => {
      const box = node.getBoundingClientRect();
      const page = node.closest(".paper-page")!.getBoundingClientRect();
      return { ratio: Math.abs(box.width / box.height - node.naturalWidth / node.naturalHeight), inside: box.bottom <= page.bottom + 1 && box.right <= page.right + 1 };
    });
    expect(fit.ratio).toBeLessThan(0.02);
    expect(fit.inside).toBe(true);
  }
});

test("newspaper keeps flat readable pages with reduced motion and on narrow screens", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.goto("/");
  const root = page.locator(".landing-walkthrough");
  await expect(root).toHaveAttribute("data-paper-motion", "ready");
  await expect(root).not.toHaveAttribute("data-paper-book");
  await expect(page.locator(".paper-curl")).toHaveCount(0);
  await expect(page.locator("#walkthrough-title")).toBeVisible();
  await expect(page.locator(".paper-shot")).toHaveCount(3);
  for (const shot of await page.locator(".paper-shot").all()) await expect(shot).toBeVisible();
  await expect(page.locator(".paper-headline")).toHaveCount(3);
  await page.emulateMedia({ reducedMotion: "no-preference" });
  await expect(root).toHaveAttribute("data-paper-book", "");
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(root).not.toHaveAttribute("data-paper-book");
  await expect(page.locator(".paper-curl")).toHaveCount(0);
  expect(await page.locator(".paper-leaf").first().evaluate((node) => node.style.getPropertyValue("--turn"))).toBe("");
  await page.locator(".paper-book").scrollIntoViewIfNeeded();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
});

test("tablets turn the newspaper and phones get legible phone-layout prints", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "no-preference" });
  await page.setViewportSize({ width: 768, height: 1024 });
  await page.goto("/");
  const root = page.locator(".landing-walkthrough");
  await expect(root).toHaveAttribute("data-paper-book", "");
  const shot = page.locator(".paper-shot").first();
  await shot.scrollIntoViewIfNeeded();
  await expect.poll(() => shot.evaluate((node: HTMLImageElement) => node.currentSrc)).toContain("step-choose-mobile.jpg");
  expect(await page.locator(".paper-book > .paper-page, .paper-leaf > .paper-page").evaluateAll((pages) => pages.every((node) => node.scrollHeight <= node.clientHeight))).toBe(true);
  // Prints shrink to fit their page instead of being cropped.
  for (const print of await page.locator(":is(.paper-book, .paper-leaf) > .paper-page .paper-shot").all()) {
    await expect.poll(() => print.evaluate((node: HTMLImageElement) => node.complete && node.naturalWidth > 0)).toBe(true);
    const fit = await print.evaluate((node: HTMLImageElement) => {
      const box = node.getBoundingClientRect();
      const page = node.closest(".paper-page")!.getBoundingClientRect();
      return { ratio: Math.abs(box.width / box.height - node.naturalWidth / node.naturalHeight), inside: box.bottom <= page.bottom + 1 && box.right <= page.right + 1 };
    });
    expect(fit.ratio).toBeLessThan(0.02);
    expect(fit.inside).toBe(true);
  }
  await page.setViewportSize({ width: 700, height: 900 });
  await expect(root).not.toHaveAttribute("data-paper-book");
  await expect(root).toHaveAttribute("data-paper-flip", "");
  await page.setViewportSize({ width: 390, height: 844 });
  await shot.scrollIntoViewIfNeeded();
  await expect.poll(() => shot.evaluate((node: HTMLImageElement) => node.currentSrc)).toContain("step-choose-mobile.jpg");
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
});

const revealChapters = [
  { name: "project", selectors: [".section-intro", ".project-premise", ".landing-editions article", ".coverage-note"] },
  { name: "reading", selectors: [".coverage-list li", ".walkthrough-intro", "#latest-news .article-row", ".reading-controls"] },
  { name: "closing", selectors: [".landing-direction > div", ".landing-questions h2", ".landing-questions details", ".closing-section"] },
];

for (const chapter of revealChapters) {
test(`landing ${chapter.name} enters once going down and rewinds when scrolled back above it`, async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "no-preference" });
  await page.addInitScript(() => {
    const original = Element.prototype.animate;
    Element.prototype.animate = function (frames, options) {
      // Entrances start transparent; rewinds start from the visible frame.
      if (this instanceof HTMLElement && this.hasAttribute("data-landing-reveal") && Array.isArray(frames) && Number(frames[0]?.opacity) === 0) this.dataset.testEntrances = String(Number(this.dataset.testEntrances ?? 0) + 1);
      return original.call(this, frames, options);
    };
  });
  await page.clock.install();
  await page.goto("/");
  await expect(page.locator("#latest-news .article-row")).toHaveCount(3);
  for (const selector of chapter.selectors) {
    const target = page.locator(selector).first();
    const scrollToTarget = async (offset: "center" | "past" | "below") => target.evaluate(async (node, where) => {
      document.documentElement.style.scrollBehavior = "auto";
      // A pinned heading reports its pinned position; its real place is the top of its track.
      const anchor = where === "below" ? node.closest(".paper-track") ?? node : node;
      const box = node.getBoundingClientRect(); const top = (where === "below" ? anchor.getBoundingClientRect().top : box.top) + scrollY;
      scrollTo(0, where === "center" ? top + Math.min(box.height / 2, innerHeight / 4) - innerHeight / 2 : where === "past" ? top + box.height + innerHeight + 160 : Math.max(0, top - innerHeight - 200));
      await new Promise<void>((resolve) => requestAnimationFrame(() => requestAnimationFrame(() => resolve())));
    }, offset);
    // Each block starts from a fresh page, so earlier jumps leave no state, and
    // is approached from above, as a reader scrolls, so it waits before entering.
    if (selector !== chapter.selectors[0]) {
      await page.goto("/");
      await expect(page.locator("#latest-news .article-row")).toHaveCount(3);
    }
    await pauseClock(page);
    await scrollGradually(page, await target.evaluate((node) => {
      const box = node.getBoundingClientRect();
      return box.top + scrollY + Math.min(box.height / 2, innerHeight / 4) - innerHeight / 2;
    }));
    await expect.poll(() => target.getAttribute("data-test-entrances").then(Number)).toBeGreaterThan(0);
    await page.clock.resume();
    const count = Number(await target.getAttribute("data-test-entrances"));
    await page.evaluate(async () => {
      document.documentElement.style.scrollBehavior = "auto"; scrollBy(0, 8); scrollBy(0, -8);
      await new Promise<void>((resolve) => requestAnimationFrame(() => requestAnimationFrame(() => resolve())));
    });
    await expect(target).toHaveAttribute("data-test-entrances", String(count));
    // Scrolling down past a block and back keeps it in place: no replay.
    await scrollToTarget("past");
    await scrollToTarget("center");
    await expect(target).toHaveAttribute("data-test-entrances", String(count));
    await expect(target).not.toHaveAttribute("data-reveal-pending");
    // Scrolling back up until it sinks below the fold rewinds it; going down plays it again.
    const canSink = await target.evaluate((node) => node.getBoundingClientRect().top + scrollY > innerHeight + 80);
    if (!canSink) continue;
    await scrollToTarget("below");
    // Rewound below the screen; at rest it stays visible there instead of waiting.
    await expect.poll(() => target.evaluate((node) => node.getAnimations().length), { timeout: 5000 }).toBe(0);
    await expect(target).not.toHaveAttribute("data-reveal-pending");
    await pauseClock(page);
    await scrollGradually(page, await target.evaluate((node) => {
      const box = node.getBoundingClientRect();
      return box.top + scrollY + Math.min(box.height / 2, innerHeight / 4) - innerHeight / 2;
    }));
    await expect(target).toHaveAttribute("data-test-entrances", String(count + 1));
    await expect(target).not.toHaveAttribute("data-reveal-pending", { timeout: 5000 });
    await page.clock.resume();
  }
});
}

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
  // A paused playState can still have a pending compositor pause task.
  const pause = await skeleton.evaluate(async (node) => {
    const animation = node.getAnimations()[0];
    await animation.ready;
    return { time: Number(animation.currentTime), pending: animation.pending, state: animation.playState, same: node.getAnimations()[0] === animation };
  });
  expect(pause).toMatchObject({ pending: false, state: "paused", same: true });
  const pausedAt = pause.time;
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
      if (this.matches(".cover-paper, [data-cover-part]")) {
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
        clip: getComputedStyle(node.querySelector(".cover-paper")!).clipPath,
        titleOffsets: Array.from(node.querySelectorAll('[data-cover-part="title"]')).map((part) => new DOMMatrixReadOnly(getComputedStyle(part).transform).m42),
      };
    });
    for (const animation of animations) animation.currentTime = 0;
    Object.defineProperty(document, "visibilityState", { configurable: true, value: "hidden" });
    document.dispatchEvent(new Event("visibilitychange"));
    const afterHidden = { remaining: node.getAnimations({ subtree: true }).length, clip: getComputedStyle(node.querySelector(".cover-paper")!).clipPath,
      titleOffsets: Array.from(node.querySelectorAll('[data-cover-part="title"]')).map((part) => new DOMMatrixReadOnly(getComputedStyle(part).transform).m42) };
    Reflect.deleteProperty(document, "visibilityState");
    document.dispatchEvent(new Event("visibilitychange"));
    return { frames, end, afterHidden };
  });
  // Deliberate, slower entrances (1s plus a 140ms stagger) still finish well under two seconds.
  expect(samples.end).toBeLessThanOrEqual(1800);
  expect(samples.frames[0].clip).not.toBe(samples.frames[1].clip);
  expect(samples.frames[0].titleOffsets.every((offset) => offset > 0)).toBe(true);
  expect(new Set(samples.frames[1].titleOffsets).size).toBe(3);
  expect(samples.frames[2].titleOffsets).toEqual([0, 0, 0]);
  expect(samples.afterHidden).toEqual({ remaining: 0, clip: "none", titleOffsets: [0, 0, 0] });
});

test("walkthrough newspaper stays separate from publications", async ({ page }) => {
  let calls = 0;
  await page.route(newsURL, async (route) => {
    calls++;
    await route.fulfill({ json: { items: [], next_before: null, next_cursor: null, reading_language: "pt-BR" } });
  });
  await page.goto("/");
  // The first match is the readable page; later ones are aria-hidden bending copies.
  const shot = page.locator(".paper-shot").first();
  await shot.scrollIntoViewIfNeeded();
  await expect(shot).toBeVisible();
  // Prints load lazily; the first one must actually decode once it is near the viewport.
  await expect.poll(() => shot.evaluate((node: HTMLImageElement) => node.complete && node.naturalWidth > 0)).toBe(true);
  await expect(page.locator(".walkthrough-screen figcaption")).toHaveText("Demonstração da interface. Conteúdo apenas ilustrativo.");
  await expect(page.locator(".walkthrough-screen a, .walkthrough-screen button, .walkthrough-screen input")).toHaveCount(0);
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
  expect(order.indexOf("latest-news")).toBeLessThan(order.indexOf("pace"));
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
  await expect(page.locator("#pace-title")).toBeVisible();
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
        await page.locator(".paper-book").scrollIntoViewIfNeeded();
        expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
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
      records.push({ target: this.matches("[data-hero-reveal]") ? "hero-copy" : this.closest(".reading-section") ? "reading-content" : this.className, duration: String(typeof options === "number" ? options : options?.duration) });
      return original.call(this, frames, options);
    };
  });
  await page.clock.install();
  await page.goto("/");
  await expect(page.locator("#latest-news .article-row")).toHaveCount(3);
  expect(await page.evaluate(() => window.landingMotionRecords.filter((record) => record.target === "hero-copy").length)).toBe(6);
  expect(await page.evaluate(() => window.landingMotionRecords.some((record) => record.target === "cover-paper"))).toBe(true);
  await expect(page.locator(".landing-direction dl > div").last()).not.toHaveAttribute("data-reveal-pending");
  const poster = page.locator(".editorial-cover");
  await expect.poll(() => poster.evaluate((node) => node.getAnimations().filter((animation) => animation.playState === "running").length)).toBe(0);
  await poster.hover();
  await expect.poll(() => poster.evaluate((node) => new DOMMatrixReadOnly(getComputedStyle(node).transform).m42)).toBeLessThan(-6);
  await pauseClock(page);
  await scrollGradually(page, await page.locator(".reading-section").evaluate((node) => node.getBoundingClientRect().top + scrollY));
  await expect.poll(() => page.evaluate(() => window.landingMotionRecords.some((record) => record.target === "reading-content"))).toBe(true);
  await page.clock.resume();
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
  await page.clock.install();
  await page.goto("/");
  await expect(page.locator(".landing-page")).toHaveAttribute("data-landing-motion", "ready");
  await expect(page.locator("#latest-news .article-row")).toHaveCount(3);
  const target = page.locator(".landing-direction dl > div").last();
  // Content out of reach stays visible; it waits only once scrolled within reach.
  await expect(target).not.toHaveAttribute("data-reveal-pending");
  await pauseClock(page);
  await scrollEdge(target, -100);
  await expect(target).toHaveAttribute("data-reveal-pending", "");
  await scrollEdge(target, 80);
  await expect(target).toHaveAttribute("data-reveal-pending", "");
  await scrollEdge(target, 200);
  await expect(target).not.toHaveAttribute("data-reveal-pending");
  await page.clock.resume();
  await expect.poll(() => target.evaluate((node) => getComputedStyle(node).opacity)).toBe("1");
  await page.setViewportSize({ width: 390, height: 844 });
  await page.reload();
  const rows = page.locator("#latest-news .article-row");
  await expect(rows).toHaveCount(3);
  await rows.first().scrollIntoViewIfNeeded();
  await expect(rows.first()).not.toHaveAttribute("data-reveal-pending");
  await pauseClock(page);
  await scrollEdge(rows.last(), -60);
  await expect(rows.last()).toHaveAttribute("data-reveal-pending", "");
  await page.clock.resume();
  await rows.last().scrollIntoViewIfNeeded();
  await expect(rows.last()).not.toHaveAttribute("data-reveal-pending");
});

// Text the server already painted on screen must not hide to replay an entrance
// once the page hydrates, at any scroll position the reader lands on.
test("blocks already on screen never hide after hydration", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "no-preference" });
  await page.addInitScript(() => {
    const hidden: string[] = [];
    (window as unknown as { hiddenAfterPaint: string[] }).hiddenAfterPaint = hidden;
    new MutationObserver((records) => {
      for (const record of records) {
        const node = record.target as HTMLElement;
        if (!node.hasAttribute("data-reveal-pending") || node.closest(".cover-stage")) continue;
        const box = node.getBoundingClientRect();
        if (box.top < innerHeight && box.bottom > 0) hidden.push(node.className || node.tagName);
      }
    }).observe(document, { subtree: true, attributes: true, attributeFilter: ["data-reveal-pending"] });
  });
  for (const viewport of [{ width: 1280, height: 900 }, { width: 390, height: 844 }]) {
    await page.setViewportSize(viewport);
    await page.goto("/");
    await expect(page.locator(".landing-page")).toHaveAttribute("data-landing-motion", "ready");
    await expect(page.locator("#latest-news .article-row")).toHaveCount(3);
    await page.waitForTimeout(500);
    expect(await page.evaluate(() => (window as unknown as { hiddenAfterPaint: string[] }).hiddenAfterPaint)).toEqual([]);
  }
});

// Scrolling back up rewinds a block only once it is entirely below the
// viewport; while part of it is visible it stays shown.
test("scrolling back keeps partly visible blocks shown", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "no-preference" });
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.goto("/");
  await expect(page.locator(".landing-page")).toHaveAttribute("data-landing-motion", "ready");
  await expect(page.locator("#latest-news .article-row")).toHaveCount(3);
  const target = page.locator(".landing-direction dl > div").last();
  const scrollTop = (offset: number) => target.evaluate(async (node, offset) => {
    document.documentElement.style.scrollBehavior = "auto";
    window.scrollTo(0, node.getBoundingClientRect().top + scrollY - offset);
    await new Promise<void>((resolve) => requestAnimationFrame(() => requestAnimationFrame(() => resolve())));
  }, offset);
  await scrollTop(200);
  await expect(target).not.toHaveAttribute("data-reveal-pending");
  await expect.poll(() => target.evaluate((node) => getComputedStyle(node).opacity)).toBe("1");
  // 80px of the block still visible at the bottom: it must not hide.
  await scrollTop(900 - 80);
  await page.waitForTimeout(1500);
  await expect(target).not.toHaveAttribute("data-reveal-pending");
  expect(await target.evaluate((node) => getComputedStyle(node).opacity)).toBe("1");
  // Entirely below the viewport: now it rewinds.
  await scrollTop(900 + 40);
  await expect(target).toHaveAttribute("data-reveal-pending", "", { timeout: 5000 });
});

test("landing stays readable without JavaScript", async ({ browser, baseURL, clientAddress }) => {
  const context = await browser.newContext({ extraHTTPHeaders: { "X-Forwarded-For": clientAddress }, javaScriptEnabled: false });
  const page = await context.newPage();
  await page.goto(baseURL!);
  await expect(page.locator("#hero-title")).toBeVisible();
  await expect(page.locator(".landing-editions")).toBeVisible();
  await expect(page.locator(".editorial-cover")).toBeVisible();
  await expect(page.locator(".landing-editions").getByRole("link", { name: "Notícias" })).toHaveAttribute("href", "/feed");
  await expect(page.locator(".landing-editions").getByRole("link", { name: "Papers" })).toHaveAttribute("href", "/papers");
  await expect(page.locator(".closing-section").getByRole("link", { name: "Abrir o feed de hoje" })).toHaveAttribute("href", "/feed");
  await expect(page.locator(".paper-shot")).toHaveCount(3);
  await expect(page.locator(".landing-questions details")).toHaveCount(6);
  await expect(page.locator(".coverage-list li")).toHaveCount(6);
  await page.locator(".landing-questions details").first().locator("summary").click();
  await expect(page.locator(".landing-questions details").first().locator("p")).toBeVisible();
  expect(await page.locator("[data-reveal-pending]").count()).toBe(0);
  await context.close();
});

test("at rest nothing waits hidden, so full-page captures and print show every block", async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.emulateMedia({ reducedMotion: "no-preference" });
  await page.clock.install();
  await page.goto("/");
  await expect(page.locator(".landing-page")).toHaveAttribute("data-landing-motion", "ready");
  await expect(page.locator("#latest-news .article-row")).toHaveCount(3);
  const hidden = () => page.evaluate(() => [...document.querySelectorAll<HTMLElement>("[data-landing-reveal]")]
    .filter((node) => !node.closest(".cover-stage") && Number(getComputedStyle(node).opacity) < 1).map((node) => node.className));
  // Including the section right below the hero, within half a viewport of the fold.
  expect(await page.locator(".why-problem").evaluate((node) => node.getBoundingClientRect().top < innerHeight * 1.5)).toBe(true);
  await expect.poll(hidden).toEqual([]);
  await page.screenshot({ fullPage: true });
  expect(await hidden()).toEqual([]);
  // A block near the fold waits while scrolling, then shows once scrolling stops.
  const near = page.locator(".why-problem");
  await pauseClock(page);
  await scrollEdge(near, -40);
  await expect(near).toHaveAttribute("data-reveal-pending", "");
  await page.clock.runFor(150);
  expect(await near.getAttribute("data-reveal-pending")).toBe("");
  await page.clock.runFor(100);
  expect(await near.getAttribute("data-reveal-pending")).toBeNull();
  await page.clock.resume();
  // Down to the end and back: nothing stays hidden at rest.
  await page.evaluate(async () => {
    document.documentElement.style.scrollBehavior = "auto";
    for (let y = 0; y < document.body.scrollHeight; y += 300) { scrollTo(0, y); await new Promise((resolve) => setTimeout(resolve, 30)); }
    for (let y = document.body.scrollHeight; y >= 0; y -= 300) { scrollTo(0, y); await new Promise((resolve) => setTimeout(resolve, 30)); }
  });
  await expect.poll(hidden, { timeout: 5000 }).toEqual([]);
  // Print never hides a waiting block.
  await near.evaluate((node) => node.setAttribute("data-reveal-pending", ""));
  await page.emulateMedia({ media: "print" });
  expect(await near.evaluate((node) => getComputedStyle(node).opacity)).toBe("1");
});

test("a block resting at the edge of reach settles instead of toggling", async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.emulateMedia({ reducedMotion: "no-preference" });
  await page.goto("/");
  await expect(page.locator(".landing-page")).toHaveAttribute("data-landing-motion", "ready");
  const target = page.locator(".project-premise");
  // Scroll gradually until its top rests just inside the reach boundary (1.5 viewports).
  await scrollGradually(page, await target.evaluate((node) => node.getBoundingClientRect().top + scrollY - innerHeight * 1.5 + 10));
  const changes = await target.evaluate((node) => new Promise<number>((resolve) => {
    let count = 0;
    const watcher = new MutationObserver((records) => { count += records.length; });
    watcher.observe(node, { attributes: true, attributeFilter: ["data-reveal-pending"] });
    setTimeout(() => { watcher.disconnect(); resolve(count); }, 1000);
  }));
  // At most the single release when scrolling settles.
  expect(changes).toBeLessThanOrEqual(1);
  await expect(target).not.toHaveAttribute("data-reveal-pending");
});

test("in-page header links glide and play the destination's entrance", async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.emulateMedia({ reducedMotion: "no-preference" });
  await page.addInitScript(() => {
    const original = Element.prototype.animate;
    Element.prototype.animate = function (frames, options) {
      if (this instanceof HTMLElement && this.hasAttribute("data-landing-reveal") && Array.isArray(frames) && Number(frames[0]?.opacity) === 0) this.dataset.testEntrances = String(Number(this.dataset.testEntrances ?? 0) + 1);
      return original.call(this, frames, options);
    };
  });
  await page.goto("/");
  await expect(page.locator(".landing-page")).toHaveAttribute("data-landing-motion", "ready");
  await page.locator('header a[href="#reading"]').click();
  await expect.poll(() => page.evaluate(() => document.querySelectorAll("#reading [data-test-entrances]").length), { timeout: 5000 }).toBeGreaterThan(0);
});
