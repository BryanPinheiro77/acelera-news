"use client";

import { useEffect } from "react";

// Progressive enhancement: server content needs no animation to remain readable.
export function LandingMotion() {
  useEffect(() => {
    const root = document.querySelector<HTMLElement>(".landing-page");
    if (!root || typeof root.animate !== "function" || typeof IntersectionObserver === "undefined") return;
    const preference = window.matchMedia("(prefers-reduced-motion: reduce)");
    const styles = getComputedStyle(root);
    const animations = new Map<Animation, HTMLElement>();
    const observed = new Set<HTMLElement>();
    const appeared = new WeakSet<HTMLElement>();
    const armed = new WeakSet<HTMLElement>();
    // Keep at least 256px usable, or the entire viewport when it is shorter.
    function viewportInset() { return Math.min(128, Math.max(0, (window.innerHeight - 256) / 2)); }
    let inset = viewportInset();
    function milliseconds(token: string) {
      const value = styles.getPropertyValue(token).trim();
      const number = Number.parseFloat(value);
      return Number.isFinite(number) ? number * (value.endsWith("ms") ? 1 : 1000) : 0;
    }
    function cancel() { for (const animation of animations.keys()) animation.cancel(); animations.clear(); }
    function cancelOwner(owner: HTMLElement) {
      for (const [animation, target] of animations) if (target === owner) { animation.cancel(); animations.delete(animation); }
    }
    function play(element: HTMLElement, owner: HTMLElement, frames: Keyframe[], duration: number, delay = 0) {
      const animation = element.animate(frames, { duration, delay, easing: styles.getPropertyValue("--ease-out").trim(), fill: "backwards" });
      animations.set(animation, owner);
      animation.onfinish = () => animations.delete(animation);
    }
    function enter(element: HTMLElement, delay = 0) {
      element.removeAttribute("data-reveal-pending");
      appeared.add(element); armed.delete(element);
      if (preference.matches || document.visibilityState !== "visible" || element.contains(document.activeElement)) return;
      cancelOwner(element);
      if (element.classList.contains("cover-stage")) {
        // One editorial composition: reveal the sheet, set its masthead, then
        // typeset whole title lines. The inner cover still owns its hover tilt.
        const stagger = milliseconds("--dur-stagger");
        const paper = element.querySelector<HTMLElement>(".cover-paper");
        if (paper) play(paper, element, [{ clipPath: "inset(0 100% 0 0)" }, { clipPath: "inset(0 0 0 0)" }], milliseconds("--dur-landing"));
        element.querySelectorAll<HTMLElement>("[data-cover-part]").forEach((part, index) => {
          const title = part.dataset.coverPart === "title";
          play(part, element, title ? [{ transform: "translateY(110%)" }, { transform: "translateY(0)" }] : [{ opacity: 0 }, { opacity: 1 }], milliseconds(title ? "--dur-landing" : "--dur-base"), (index + 1) * stagger);
        });
        return;
      }
      const hero = element.hasAttribute("data-hero-reveal");
      const editorial = element.matches(".article-row, .skeleton-row, .landing-editions > article");
      const heading = element.matches(".section-intro, .coverage-note, .landing-recent-header, .reading-overview, .walkthrough-intro, h2, .closing-section") || element.querySelector(":scope > h2") !== null;
      const frames = hero ? [{ transform: "translateY(32px)", opacity: 0 }, { transform: "translateY(0)", opacity: 1 }]
        : editorial ? [{ transform: "translateY(20px)", opacity: 0.65 }, { transform: "translateY(0)", opacity: 1 }]
        : heading ? [{ transform: "translateY(18px)", opacity: 0.2 }, { transform: "translateY(0)", opacity: 1 }]
        : [{ opacity: 0.3 }, { opacity: 1 }];
      play(element, element, frames, milliseconds(hero ? "--dur-reveal" : "--dur-landing"), delay);
    }
    function createObserver() { return new IntersectionObserver((entries) => {
      let editorialIndex = 0;
      for (const entry of entries) {
        const element = entry.target;
        if (!(element instanceof HTMLElement)) continue;
        element.toggleAttribute("data-landing-visible", entry.isIntersecting);
        if (entry.isIntersecting && element.hasAttribute("data-landing-reveal") && armed.has(element) && !document.documentElement.classList.contains("theme-reveal-active")) {
          const editorial = element.matches(".article-row, .skeleton-row, .landing-editions > article");
          enter(element, editorial ? Math.min(editorialIndex++, 2) * milliseconds("--dur-stagger") : 0);
        }
      }
    }, { threshold: 0, rootMargin: `-${inset}px 0px -${inset}px 0px` }); }
    let observer = createObserver();
    // Re-arm only after a genuine full exit, far from the entrance threshold.
    // Content remains readable outside its first deferred entrance.
    const exits = new IntersectionObserver((entries) => {
      if (preference.matches || document.visibilityState !== "visible" || document.documentElement.classList.contains("theme-reveal-active")) return;
      for (const entry of entries) {
        const element = entry.target;
        if (element instanceof HTMLElement && !entry.isIntersecting && appeared.has(element) && !element.contains(document.activeElement)) {
          armed.add(element); cancelOwner(element);
        }
      }
    }, { threshold: 0, rootMargin: "80px 0px 80px 0px" });
    const selector = "[data-landing-reveal], [data-landing-watch]";
    function register(element: HTMLElement) {
      if (observed.has(element)) return;
      observed.add(element);
      armed.add(element);
      // Only below-fold blocks wait. Initially visible content never depends on
      // an observer callback, and reduced motion always keeps content visible.
      if (element.hasAttribute("data-landing-reveal") && element.getBoundingClientRect().top >= window.innerHeight - inset && !preference.matches) element.setAttribute("data-reveal-pending", "");
      observer.observe(element);
      if (element.hasAttribute("data-landing-reveal")) exits.observe(element);
    }
    function visit(node: HTMLElement, action: (element: HTMLElement) => void) {
      if (node.matches(selector)) action(node);
      node.querySelectorAll<HTMLElement>(selector).forEach(action);
    }
    visit(root, register);
    root.querySelectorAll<HTMLElement>("[data-hero-reveal]").forEach((element, index) => enter(element, index * milliseconds("--dur-stagger")));
    // News replaces its pending subtree after the request. Only added/removed
    // reveal roots are registered; existing text is never rescanned.
    const additions = new MutationObserver((records) => {
      for (const record of records) {
        for (const node of record.removedNodes) if (node instanceof HTMLElement) visit(node, (element) => {
          observer.unobserve(element); exits.unobserve(element); observed.delete(element);
          cancelOwner(element);
          element.removeAttribute("data-reveal-pending"); element.removeAttribute("data-landing-visible");
        });
        for (const node of record.addedNodes) if (node instanceof HTMLElement) visit(node, register);
      }
    });
    const main = root.querySelector("main");
    if (main) additions.observe(main, { childList: true, subtree: true });
    function showPending() {
      for (const element of observed) element.removeAttribute("data-reveal-pending");
      cancel();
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
      for (const element of observed) if (element.contains(event.target)) {
        element.removeAttribute("data-reveal-pending"); appeared.add(element); armed.delete(element);
      }
      for (const [animation, target] of animations) if (target.contains(event.target)) { animation.cancel(); animations.delete(animation); }
    }
    function resized() {
      const nextInset = viewportInset();
      if (nextInset === inset) return;
      cancel();
      // Resizing must neither retain a visible placeholder nor replay the
      // content the reader already has on screen. Never re-hide released text.
      for (const element of observed) {
        const box = element.getBoundingClientRect();
        if (box.bottom > 0 && box.top < window.innerHeight) {
          element.removeAttribute("data-reveal-pending");
          appeared.add(element); armed.delete(element);
        }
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
    return () => {
      additions.disconnect(); observer.disconnect(); exits.disconnect(); showPending();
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
