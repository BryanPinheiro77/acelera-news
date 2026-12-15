"use client";

import { useEffect } from "react";

// Progressive enhancement: static content stays visible if scripts cannot run.
export function LandingMotion() {
  useEffect(() => {
    const root = document.querySelector<HTMLElement>(".landing-page");
    if (!root || typeof root.animate !== "function") return;
    const preference = window.matchMedia("(prefers-reduced-motion: reduce)");
    const animations = new Set<Animation>();
    const styles = getComputedStyle(root);
    function milliseconds(token: string) {
      const value = styles.getPropertyValue(token).trim();
      const number = Number.parseFloat(value);
      return Number.isFinite(number) ? number * (value.endsWith("ms") ? 1 : 1000) : 0;
    }
    function cancel() { for (const animation of animations) animation.cancel(); animations.clear(); }
    function animate(element: HTMLElement, frames: Keyframe[], token: string) {
      if (preference.matches || document.visibilityState !== "visible") return;
      const animation = element.animate(frames, { duration: milliseconds(token), easing: styles.getPropertyValue("--ease-out").trim() });
      animations.add(animation);
      animation.onfinish = () => animations.delete(animation);
    }
    const poster = root.querySelector<HTMLElement>(".cover-stage");
    if (poster) {
      const box = poster.getBoundingClientRect();
      if (box.bottom > 0 && box.top < window.innerHeight) {
        animate(poster, [{ transform: "translateY(18px) rotate(-2deg) scale(0.98)" }, { transform: "none" }], "--dur-landing");
      }
    }
    const observed = new WeakSet<Element>();
    const revealed = new WeakSet<Element>();
    const observer = typeof IntersectionObserver === "undefined" ? null : new IntersectionObserver((entries) => {
      for (const entry of entries) {
        if (!(entry.target instanceof HTMLElement)) continue;
        entry.target.toggleAttribute("data-landing-visible", entry.isIntersecting);
        if (!entry.isIntersecting || revealed.has(entry.target)) continue;
        revealed.add(entry.target);
        animate(entry.target, [{ transform: "translateY(28px)", opacity: 0.7 }, { transform: "none", opacity: 1 }], "--dur-reveal");
      }
    }, { threshold: 0.08, rootMargin: "0px 0px -40px 0px" });
    function register() {
      root?.querySelectorAll<HTMLElement>("[data-landing-reveal]").forEach((section) => {
        if (!observed.has(section)) { observed.add(section); observer?.observe(section); }
      });
    }
    register();
    // News may mount after the initial public read. Watch only main's direct
    // children, not article text or an unbounded subtree.
    const main = root.querySelector("main");
    const additions = typeof MutationObserver === "undefined" ? null : new MutationObserver((records) => {
      for (const record of records) for (const node of record.removedNodes) {
        if (node instanceof HTMLElement && observed.has(node)) {
          observer?.unobserve(node);
          observed.delete(node);
          node.removeAttribute("data-landing-visible");
        }
      }
      register();
    });
    if (main) additions?.observe(main, { childList: true });
    function visibilityChanged() {
      const hidden = document.visibilityState !== "visible";
      root?.toggleAttribute("data-page-hidden", hidden);
      if (hidden) cancel();
    }
    visibilityChanged();
    preference.addEventListener("change", cancel);
    document.addEventListener("visibilitychange", visibilityChanged);
    return () => { additions?.disconnect(); observer?.disconnect(); cancel(); root.removeAttribute("data-page-hidden"); root.querySelectorAll("[data-landing-visible]").forEach((section) => section.removeAttribute("data-landing-visible")); preference.removeEventListener("change", cancel); document.removeEventListener("visibilitychange", visibilityChanged); };
  }, []);
  return null;
}
