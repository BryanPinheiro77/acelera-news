"use client";

import { useEffect } from "react";

export function LandingWalkthroughMotion() {
  useEffect(() => {
    const root = document.querySelector<HTMLElement>(".landing-walkthrough");
    const steps = Array.from(root?.querySelectorAll<HTMLLabelElement>(".walkthrough-steps label") ?? []);
    const inputs = steps.map((step) => step.querySelector("input"));
    const fieldset = root?.querySelector("fieldset");
    const screen = root?.querySelector<HTMLElement>(".walkthrough-screen");
    if (!root || !screen || !fieldset || steps.length !== 3 || typeof IntersectionObserver === "undefined") return;
    const preference = matchMedia("(prefers-reduced-motion: reduce)");
    let animation: Animation | undefined;
    let frame = 0;
    let active = false;
    let disposed = false;
    let manualAt: number | undefined;
    let previous: number[] | undefined;

    function cancel() { animation?.cancel(); animation = undefined; }
    function animatePanel() {
      cancel();
      if (preference.matches || document.visibilityState !== "visible" || document.documentElement.classList.contains("theme-reveal-active")) return;
      const panel = Array.from(screen!.querySelectorAll<HTMLElement>(".demo-panel")).find((node) => getComputedStyle(node).visibility === "visible");
      if (!panel || typeof panel.animate !== "function") return;
      const style = getComputedStyle(root!);
      animation = panel.animate([{ opacity: 0.2, transform: "translateY(24px)" }, { opacity: 1, transform: "translateY(0)" }],
        { duration: Number.parseFloat(style.getPropertyValue("--dur-panel")), easing: style.getPropertyValue("--ease-out").trim() });
    }
    function manualChanged() { manualAt = scrollY; previous = undefined; animatePanel(); }
    function reconcile() {
      frame = 0;
      if (!active || !root!.hasAttribute("data-tour-sticky") || document.visibilityState !== "visible" || document.documentElement.classList.contains("theme-reveal-active")) return;
      const focused = document.activeElement;
      if (focused && fieldset!.contains(focused) && focused.matches(":focus-visible")) return;
      if (manualAt !== undefined && Math.abs(scrollY - manualAt) < Math.max(160, innerHeight * 0.35)) return;
      manualAt = undefined;
      const box = screen!.getBoundingClientRect();
      const center = root!.hasAttribute("data-tour-sticky") ? box.top + box.height / 2 : innerHeight / 2;
      const relative = steps.map((step) => { const rect = step.getBoundingClientRect(); return rect.top + rect.height / 2 - center; });
      const crossed = relative.map((distance, index) => ({ distance, index })).filter(({ distance, index }) =>
        Math.abs(distance) <= 16 || !previous || (distance < 0) !== (previous[index] < 0));
      previous = relative;
      const next = crossed.sort((a, b) => Math.abs(a.distance) - Math.abs(b.distance))[0]?.index;
      const input = next === undefined ? undefined : inputs[next];
      if (!input || input.checked) return;
      input.checked = true;
      animatePanel();
    }
    // At most one scheduled read of three labels, only while this chapter is
    // on screen. No perpetual loop, React scroll state or page-scroll writes.
    function schedule() {
      if (active && document.visibilityState === "visible" && !frame) frame = requestAnimationFrame(reconcile);
    }
    function measure() {
      if (disposed) return;
      const height = screen!.offsetHeight;
      root!.style.setProperty("--tour-screen-height", height + "px");
      root!.style.setProperty("--tour-top", Math.max(24, (innerHeight - height) / 2) + "px");
      root!.toggleAttribute("data-tour-sticky", innerWidth >= 1000 && height + 96 < innerHeight);
      previous = undefined;
      schedule();
    }
    function visibilityChanged() {
      if (document.visibilityState !== "visible") { cancel(); cancelAnimationFrame(frame); frame = 0; previous = undefined; }
    }
    function reductionChanged() { if (preference.matches) cancel(); }
    const observer = new IntersectionObserver(([entry]) => { active = entry.isIntersecting; if (active) schedule(); else previous = undefined; });
    const resize = typeof ResizeObserver === "undefined" ? undefined : new ResizeObserver(measure);
    observer.observe(root); resize?.observe(screen);
    measure();
    void document.fonts.ready.then(measure);
    fieldset.addEventListener("change", manualChanged);
    window.addEventListener("scroll", schedule, { passive: true });
    window.addEventListener("resize", measure);
    window.addEventListener("acelera-theme-reveal-start", cancel);
    document.addEventListener("visibilitychange", visibilityChanged);
    preference.addEventListener("change", reductionChanged);
    root.setAttribute("data-tour-motion", "ready");
    return () => {
      disposed = true; observer.disconnect(); resize?.disconnect(); cancel(); cancelAnimationFrame(frame);
      root.removeAttribute("data-tour-sticky"); root.removeAttribute("data-tour-motion");
      root.style.removeProperty("--tour-screen-height"); root.style.removeProperty("--tour-top");
      fieldset.removeEventListener("change", manualChanged);
      window.removeEventListener("scroll", schedule);
      window.removeEventListener("resize", measure);
      window.removeEventListener("acelera-theme-reveal-start", cancel);
      document.removeEventListener("visibilitychange", visibilityChanged);
      preference.removeEventListener("change", reductionChanged);
    };
  }, []);
  return null;
}
