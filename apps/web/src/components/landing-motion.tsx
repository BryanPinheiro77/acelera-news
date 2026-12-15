"use client";

import { useEffect } from "react";

// Progressive enhancement: the poster and text are already visible without JS.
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
    function animate(element: HTMLElement, frames: Keyframe[], token: string, delay = 0) {
      if (preference.matches || document.visibilityState !== "visible") return;
      const animation = element.animate(frames, { duration: milliseconds(token), delay, easing: styles.getPropertyValue("--ease-out").trim() });
      animations.add(animation);
      animation.onfinish = () => animations.delete(animation);
    }
    const poster = root.querySelector<HTMLElement>(".editorial-cover");
    if (poster) {
      const box = poster.getBoundingClientRect();
      if (box.bottom > 0 && box.top < window.innerHeight) {
        const pose = getComputedStyle(poster).transform;
        animate(poster, [{ transform: `translateY(10px) rotate(-1deg) scale(0.985) ${pose === "none" ? "" : pose}` }, { transform: pose }], "--dur-landing");
      }
    }
    // The four coverage entries form one short sequence, not a page-wide reveal.
    const coverage = root.querySelector<HTMLElement>(".coverage-list");
    const observer = typeof IntersectionObserver === "undefined" ? null : new IntersectionObserver((entries) => {
      for (const entry of entries) {
        if (!entry.isIntersecting) continue;
        observer?.unobserve(entry.target);
        cancel();
        coverage?.querySelectorAll<HTMLElement>("li").forEach((row, index) => {
          animate(row, [{ transform: "translateY(4px)" }, { transform: "none" }], "--dur-fast", index * milliseconds("--dur-stagger"));
        });
      }
    }, { threshold: 0.2 });
    if (coverage) observer?.observe(coverage);
    function visibilityChanged() { if (document.visibilityState !== "visible") cancel(); }
    preference.addEventListener("change", cancel);
    document.addEventListener("visibilitychange", visibilityChanged);
    return () => { observer?.disconnect(); cancel(); preference.removeEventListener("change", cancel); document.removeEventListener("visibilitychange", visibilityChanged); };
  }, []);
  return null;
}
