"use client";

import { useEffect } from "react";

// Entrance styles. A block names one with data-reveal; otherwise its role picks
// one. Every style starts fully transparent, so an entrance is always visible.
const variants = {
  rise: [{ transform: "translateY(40px) scale(0.985)", opacity: 0 }, { transform: "translateY(0) scale(1)", opacity: 1 }],
  "slide-left": [{ transform: "translateX(-56px)", opacity: 0 }, { transform: "translateX(0)", opacity: 1 }],
  "slide-right": [{ transform: "translateX(56px)", opacity: 0 }, { transform: "translateX(0)", opacity: 1 }],
  wipe: [{ clipPath: "inset(0 0 100% 0)", transform: "translateY(24px)", opacity: 0 }, { clipPath: "inset(0 0 0% 0)", transform: "translateY(0)", opacity: 1 }],
  "wipe-x": [{ clipPath: "inset(0 100% 0 0)", opacity: 0 }, { clipPath: "inset(0 0% 0 0)", opacity: 1 }],
  zoom: [{ transform: "scale(0.94)", opacity: 0 }, { transform: "scale(1)", opacity: 1 }],
  fade: [{ transform: "translateY(16px)", opacity: 0 }, { transform: "translateY(0)", opacity: 1 }],
} satisfies Record<string, Keyframe[]>;
type Variant = keyof typeof variants;
// Siblings in these groups enter one after another.
const cascade = ".article-row, .skeleton-row, .landing-editions > article, .landing-why > div, .landing-audience li, .coverage-list li, .landing-questions details, .landing-direction dl > div";

// clip-path repaints every frame; touch devices get the transform-only cousin.
const lightVariant: Partial<Record<Variant, Variant>> = { wipe: "fade", "wipe-x": "slide-left" };

function variantOf(element: HTMLElement, light: boolean): Variant {
  const chosen = pickVariant(element);
  // A block that would slide in past the right edge of the page (a full-width
  // block on phones) widens the page while it moves, so the page can be
  // dragged sideways; it slides in from the left instead.
  if (chosen === "slide-right" && element.getBoundingClientRect().right + 56 > document.documentElement.clientWidth) return "slide-left";
  return light ? lightVariant[chosen] ?? chosen : chosen;
}

function pickVariant(element: HTMLElement): Variant {
  const named = element.dataset.reveal;
  if (named && named in variants) return named as Variant;
  if (element.matches(".article-row, .skeleton-row, .landing-editions > article")) return "rise";
  if (element.matches(".section-intro, .coverage-note, .landing-recent-header, .walkthrough-intro, h2") || element.querySelector(":scope > h2")) return "wipe";
  return "fade";
}

// Progressive enhancement: server content needs no animation to remain readable.
// Scrolling down plays a block's entrance once; scrolling back up until the
// block falls below the fold rewinds it. Reversing mid-way turns the running
// animation around instead of restarting it.
export function LandingMotion() {
  useEffect(() => {
    const root = document.querySelector<HTMLElement>(".landing-page");
    if (!root || typeof root.animate !== "function" || typeof IntersectionObserver === "undefined") return;
    const preference = window.matchMedia("(prefers-reduced-motion: reduce)");
    const light = window.matchMedia("(pointer: coarse)").matches;
    const styles = getComputedStyle(root);
    const motions = new Map<HTMLElement, { animation: Animation; target: "shown" | "hidden" }>();
    const oneShots = new Set<Animation>();
    const observed = new Set<HTMLElement>();
    // Blocks the reader has seen; text already on screen at load never hides
    // to replay an entrance, which read as a flash after hydration.
    const seen = new WeakSet<HTMLElement>();
    // Blocks currently above the fold. A jump (anchor link, fast fling) can move
    // one straight below without an intersection change, so scroll rechecks them.
    const above = new Set<HTMLElement>();
    let aboveFrame = 0;
    // Keep at least 256px usable, or the entire viewport when it is shorter.
    function viewportInset() { return Math.min(128, Math.max(0, (window.innerHeight - 256) / 2)); }
    let inset = viewportInset();
    function milliseconds(token: string) {
      const value = styles.getPropertyValue(token).trim();
      const number = Number.parseFloat(value);
      return Number.isFinite(number) ? number * (value.endsWith("ms") ? 1 : 1000) : 0;
    }
    const easeOut = styles.getPropertyValue("--ease-out").trim();
    // The mirror of --ease-out, so a rewind reads as the entrance played backwards.
    const easeIn = "cubic-bezier(0.7, 0, 0.84, 0)";
    function motionAllowed() {
      return !preference.matches && document.visibilityState === "visible" && !document.documentElement.classList.contains("theme-reveal-active");
    }
    function stop(element: HTMLElement) {
      const motion = motions.get(element);
      if (motion) { motions.delete(element); motion.animation.cancel(); }
    }
    function showNow(element: HTMLElement) { stop(element); element.removeAttribute("data-reveal-pending"); }
    function stopAll() {
      for (const element of [...motions.keys()]) stop(element);
      for (const animation of oneShots) animation.cancel();
      oneShots.clear();
    }
    function drive(element: HTMLElement, show: boolean, delay = 0) {
      if (!motionAllowed() || element.contains(document.activeElement)) { if (show) showNow(element); return; }
      const target = show ? "shown" : "hidden";
      const current = motions.get(element);
      if (current) {
        if (current.target !== target) { current.target = target; current.animation.reverse(); }
        return;
      }
      if (show !== element.hasAttribute("data-reveal-pending")) return;
      const [from, to] = variants[variantOf(element, light)];
      element.removeAttribute("data-reveal-pending");
      const duration = milliseconds("--dur-landing");
      const animation = element.animate(show ? [from, to] : [to, from], { duration: show ? duration : duration * 0.8, delay: show ? delay : 0, easing: show ? easeOut : easeIn, fill: "both" });
      const motion = { animation, target } as { animation: Animation; target: "shown" | "hidden" };
      motions.set(element, motion);
      animation.onfinish = () => {
        if (motions.get(element) !== motion) return;
        motions.delete(element);
        if (motion.target === "hidden" && scrolling && armable(element.getBoundingClientRect().top)) element.setAttribute("data-reveal-pending", "");
        animation.cancel();
      };
    }
    function playOnce(element: HTMLElement, frames: Keyframe[], duration: number, delay = 0) {
      const animation = element.animate(frames, { duration, delay, easing: easeOut, fill: "backwards" });
      oneShots.add(animation);
      animation.onfinish = () => oneShots.delete(animation);
    }
    // The hero and its cover compose once on load; they sit above everything else.
    function compose(element: HTMLElement, delay = 0) {
      element.removeAttribute("data-reveal-pending");
      if (!motionAllowed()) return;
      if (element.classList.contains("cover-stage")) {
        // One editorial composition: reveal the sheet, set its masthead, then
        // typeset whole title lines. The inner cover still owns its hover tilt.
        const stagger = milliseconds("--dur-stagger");
        const paper = element.querySelector<HTMLElement>(".cover-paper");
        if (paper) playOnce(paper, [{ clipPath: "inset(0 100% 0 0)" }, { clipPath: "inset(0 0 0 0)" }], milliseconds("--dur-landing"));
        element.querySelectorAll<HTMLElement>("[data-cover-part]").forEach((part, index) => {
          const title = part.dataset.coverPart === "title";
          playOnce(part, title ? [{ transform: "translateY(110%)" }, { transform: "translateY(0)" }] : [{ opacity: 0 }, { opacity: 1 }], milliseconds(title ? "--dur-landing" : "--dur-base"), (index + 1) * stagger);
        });
        return;
      }
      playOnce(element, [{ transform: "translateY(40px)", opacity: 0 }, { transform: "translateY(0)", opacity: 1 }], milliseconds("--dur-reveal"), delay);
    }
    function createObserver() { return new IntersectionObserver((entries) => {
      let order = 0;
      for (const entry of entries) {
        const element = entry.target;
        if (!(element instanceof HTMLElement)) continue;
        element.toggleAttribute("data-landing-visible", entry.isIntersecting);
        if (!element.hasAttribute("data-landing-reveal")) continue;
        const first = entry.isIntersecting && !seen.has(element);
        if (entry.isIntersecting) seen.add(element);
        if (element.classList.contains("cover-stage")) {
          if (first) compose(element);
          continue;
        }
        if (entry.isIntersecting) above.delete(element);
        if (entry.isIntersecting) drive(element, true, element.matches(cascade) ? Math.min(order++, 5) * milliseconds("--dur-stagger") : 0);
        // Only a block that sinks back below the fold rewinds; one scrolled past upwards stays.
        // Below the trigger band. A seen block rewinds only once it is entirely
        // below the viewport; while part of it still shows, scrolling rechecks
        // it. Text painted on screen at load and not yet seen stays as it is.
        else if (entry.boundingClientRect.top >= (entry.rootBounds?.bottom ?? window.innerHeight - inset)) {
          if (entry.boundingClientRect.top >= window.innerHeight) { above.delete(element); if (seen.has(element)) drive(element, false); }
          else if (seen.has(element)) above.add(element);
        }
        // Scrolled past without being seen (a jump downwards): never leave it hidden above.
        else { above.add(element); if (element.hasAttribute("data-reveal-pending")) showNow(element); }
      }
    }, { threshold: 0, rootMargin: `-${inset}px 0px -${inset}px 0px` }); }
    let observer = createObserver();
    // A block waits hidden only while the reader is scrolling and it is close
    // below the screen (within half a viewport). At rest nothing off screen is
    // hidden, so print, full-page captures and tools that jump instead of
    // scrolling never see blank sections. Scroll events run before the frame
    // paints, so a block is hidden before it can show; when scrolling stops, a
    // block still below the screen is shown again and one peeking into the
    // bottom edge plays its entrance.
    const reach = new Set<HTMLElement>();
    let scrolling = false;
    let idleTimer = 0;
    function armable(top: number) { return top >= window.innerHeight && top < window.innerHeight * 1.5; }
    function canWait(element: HTMLElement) {
      return element.hasAttribute("data-landing-reveal") && !preference.matches && !motions.has(element) && !element.contains(document.activeElement);
    }
    const reaching = new IntersectionObserver((entries) => {
      for (const entry of entries) {
        if (!(entry.target instanceof HTMLElement)) continue;
        if (!entry.isIntersecting) { reach.delete(entry.target); continue; }
        reach.add(entry.target);
        // Reached during a scroll: it is still below the screen, so waiting now cannot flash.
        if (scrolling && motionAllowed() && canWait(entry.target) && armable(entry.target.getBoundingClientRect().top)) entry.target.setAttribute("data-reveal-pending", "");
      }
    }, { threshold: 0, rootMargin: "0px 0px 50% 0px" });
    function arm() {
      if (!motionAllowed()) return;
      for (const element of reach) if (canWait(element) && armable(element.getBoundingClientRect().top)) element.setAttribute("data-reveal-pending", "");
    }
    function settle() {
      idleTimer = 0; scrolling = false;
      for (const element of observed) {
        if (!element.hasAttribute("data-reveal-pending") || motions.has(element)) continue;
        if (element.getBoundingClientRect().top >= window.innerHeight) element.removeAttribute("data-reveal-pending");
        else drive(element, true);
      }
    }
    function recheckAbove() {
      aboveFrame = 0;
      // Rewind only text that is no longer visible at all.
      for (const element of above) if (element.getBoundingClientRect().top >= window.innerHeight) { above.delete(element); drive(element, false); }
    }
    function scrolled() {
      scrolling = true;
      arm();
      clearTimeout(idleTimer); idleTimer = window.setTimeout(settle, 200);
      if (above.size && !aboveFrame) aboveFrame = requestAnimationFrame(recheckAbove);
    }
    const selector = "[data-landing-reveal], [data-landing-watch]";
    function register(element: HTMLElement) {
      if (observed.has(element)) return;
      observed.add(element);
      // Nothing waits at load: blocks wait only while the reader scrolls.
      observer.observe(element);
      reaching.observe(element);
    }
    function visit(node: HTMLElement, action: (element: HTMLElement) => void) {
      if (node.matches(selector)) action(node);
      node.querySelectorAll<HTMLElement>(selector).forEach(action);
    }
    visit(root, register);
    root.querySelectorAll<HTMLElement>("[data-hero-reveal]").forEach((element, index) => compose(element, index * milliseconds("--dur-stagger")));
    // News replaces its pending subtree after the request. Only added/removed
    // reveal roots are registered; existing text is never rescanned.
    const additions = new MutationObserver((records) => {
      for (const record of records) {
        for (const node of record.removedNodes) if (node instanceof HTMLElement) visit(node, (element) => {
          observer.unobserve(element); reaching.unobserve(element); reach.delete(element); observed.delete(element);
          stop(element);
          element.removeAttribute("data-reveal-pending"); element.removeAttribute("data-landing-visible");
        });
        for (const node of record.addedNodes) if (node instanceof HTMLElement) visit(node, register);
      }
    });
    const main = root.querySelector("main");
    if (main) additions.observe(main, { childList: true, subtree: true });
    function showPending() {
      for (const element of observed) element.removeAttribute("data-reveal-pending");
      stopAll();
    }
    function preferenceChanged() { if (preference.matches) showPending(); }
    function visibilityChanged() {
      const hidden = document.visibilityState !== "visible";
      root?.toggleAttribute("data-page-hidden", hidden);
      if (hidden) showPending();
    }
    // Keyboard navigation reveals its destination immediately.
    function focusChanged(event: FocusEvent) {
      if (!(event.target instanceof Element)) return;
      for (const element of observed) if (element.contains(event.target)) showNow(element);
      for (const animation of oneShots) {
        const target = animation.effect instanceof KeyframeEffect ? animation.effect.target : null;
        if (target?.contains(event.target)) { animation.cancel(); oneShots.delete(animation); }
      }
    }
    function resized() {
      const nextInset = viewportInset();
      if (nextInset === inset) return;
      stopAll();
      // Resizing must neither retain a visible placeholder nor replay the
      // content the reader already has on screen. Never re-hide released text.
      for (const element of observed) {
        const box = element.getBoundingClientRect();
        if (box.bottom > 0 && box.top < window.innerHeight) element.removeAttribute("data-reveal-pending");
      }
      observer.disconnect(); inset = nextInset; observer = createObserver();
      for (const element of observed) observer.observe(element);
    }
    visibilityChanged();
    root.setAttribute("data-landing-motion", "ready");
    preference.addEventListener("change", preferenceChanged);
    document.addEventListener("visibilitychange", visibilityChanged);
    root.addEventListener("focusin", focusChanged);
    window.addEventListener("acelera-theme-reveal-start", showPending);
    window.addEventListener("resize", resized);
    window.addEventListener("scroll", scrolled, { passive: true });
    return () => {
      cancelAnimationFrame(aboveFrame);
      window.removeEventListener("scroll", scrolled);
      clearTimeout(idleTimer);
      additions.disconnect(); observer.disconnect(); reaching.disconnect(); showPending();
      root.removeAttribute("data-page-hidden"); root.removeAttribute("data-landing-motion");
      for (const element of observed) element.removeAttribute("data-landing-visible");
      preference.removeEventListener("change", preferenceChanged);
      document.removeEventListener("visibilitychange", visibilityChanged);
      root.removeEventListener("focusin", focusChanged);
      window.removeEventListener("acelera-theme-reveal-start", showPending);
      window.removeEventListener("resize", resized);
    };
  }, []);
  return null;
}
