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
    const revealed = new WeakSet<HTMLElement>();
    function milliseconds(token: string) {
      const value = styles.getPropertyValue(token).trim();
      const number = Number.parseFloat(value);
      return Number.isFinite(number) ? number * (value.endsWith("ms") ? 1 : 1000) : 0;
    }
    function cancel() { for (const animation of animations.keys()) animation.cancel(); animations.clear(); }
    function play(element: HTMLElement, owner: HTMLElement, frames: Keyframe[], duration: number, delay = 0) {
      const animation = element.animate(frames, { duration, delay, easing: styles.getPropertyValue("--ease-out").trim(), fill: "backwards" });
      animations.set(animation, owner);
      animation.onfinish = () => animations.delete(animation);
    }
    function enter(element: HTMLElement, delay = 0) {
      element.removeAttribute("data-reveal-pending");
      revealed.add(element);
      if (preference.matches || document.visibilityState !== "visible") return;
      if (element.classList.contains("cover-stage")) {
        // One editorial composition: reveal the sheet, set its masthead, then
        // typeset whole title lines. The inner cover still owns its hover tilt.
        const stagger = milliseconds("--dur-stagger");
        play(element, element, [{ clipPath: "inset(-8% 108% -8% -8%)" }, { clipPath: "inset(-8% -8% -8% -8%)" }], milliseconds("--dur-landing"));
        element.querySelectorAll<HTMLElement>("[data-cover-part]").forEach((part, index) => {
          const title = part.dataset.coverPart === "title";
          play(part, element, title ? [{ transform: "translateY(110%)" }, { transform: "translateY(0)" }] : [{ opacity: 0 }, { opacity: 1 }], milliseconds(title ? "--dur-landing" : "--dur-base"), (index + 1) * stagger);
        });
        return;
      }
      play(element, element, [
        { transform: "translateY(32px)", opacity: 0 },
        { transform: "translateY(0)", opacity: 1 },
      ], milliseconds("--dur-reveal"), delay);
    }
    const observer = new IntersectionObserver((entries) => {
      for (const entry of entries) {
        const element = entry.target;
        if (!(element instanceof HTMLElement)) continue;
        element.toggleAttribute("data-landing-visible", entry.isIntersecting);
        if (entry.isIntersecting && element.hasAttribute("data-landing-reveal") && !revealed.has(element)) enter(element);
      }
    }, { threshold: 0, rootMargin: "0px 0px -128px 0px" });
    const selector = "[data-landing-reveal], [data-landing-watch]";
    function register(element: HTMLElement) {
      if (observed.has(element)) return;
      observed.add(element);
      // Only below-fold blocks wait. Initially visible content never depends on
      // an observer callback, and reduced motion always keeps content visible.
      if (element.hasAttribute("data-landing-reveal") && element.getBoundingClientRect().top >= window.innerHeight - 128 && !preference.matches) element.setAttribute("data-reveal-pending", "");
      observer.observe(element);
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
          observer.unobserve(element); observed.delete(element);
          for (const [animation, target] of animations) if (target === element) { animation.cancel(); animations.delete(animation); }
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
        element.removeAttribute("data-reveal-pending"); revealed.add(element);
      }
      for (const [animation, target] of animations) if (target.contains(event.target)) { animation.cancel(); animations.delete(animation); }
    }
    visibilityChanged();
    root.setAttribute("data-landing-motion", "ready");
    preference.addEventListener("change", preferenceChanged);
    document.addEventListener("visibilitychange", visibilityChanged);
    root.addEventListener("focusin", focusChanged);
    return () => {
      additions.disconnect(); observer.disconnect(); showPending();
      root.removeAttribute("data-page-hidden"); root.removeAttribute("data-landing-motion");
      for (const element of observed) element.removeAttribute("data-landing-visible");
      preference.removeEventListener("change", preferenceChanged);
      document.removeEventListener("visibilitychange", visibilityChanged);
      root.removeEventListener("focusin", focusChanged);
    };
  }, []);
  return null;
}
