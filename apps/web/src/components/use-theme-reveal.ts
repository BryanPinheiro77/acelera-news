"use client";

import { useEffect, useRef } from "react";
import { flushSync } from "react-dom";

export function useThemeReveal() {
  const active = useRef<ViewTransition | null>(null);
  const animation = useRef<Animation | null>(null);
  const pending = useRef(false);
  const mounted = useRef(true);

  useEffect(() => {
    mounted.current = true;
    const reduction = window.matchMedia("(prefers-reduced-motion: reduce)");
    function interrupt() { active.current?.skipTransition(); animation.current?.cancel(); }
    function preferenceChanged() { if (reduction.matches) interrupt(); }
    function visibilityChanged() { if (document.visibilityState !== "visible") interrupt(); }
    window.addEventListener("resize", interrupt);
    reduction.addEventListener("change", preferenceChanged);
    document.addEventListener("visibilitychange", visibilityChanged);
    return () => {
      mounted.current = false;
      interrupt();
      document.documentElement.classList.remove("theme-reveal-active");
      window.removeEventListener("resize", interrupt);
      reduction.removeEventListener("change", preferenceChanged);
      document.removeEventListener("visibilitychange", visibilityChanged);
    };
  }, []);

  return async function reveal(update: () => void, button: HTMLButtonElement) {
    if (pending.current) return;
    const root = document.documentElement;
    if (!document.startViewTransition || window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
      update();
      return;
    }

    const box = button.getBoundingClientRect();
    const x = box.left + box.width / 2;
    const y = box.top + box.height / 2;
    const radius = Math.hypot(Math.max(x, innerWidth - x), Math.max(y, innerHeight - y));
    pending.current = true;
    root.classList.add("theme-reveal-active");
    window.dispatchEvent(new Event("acelera-theme-reveal-start"));
    try {
      // Theme is an external store on <html>, outside a React ViewTransition boundary.
      const transition = document.startViewTransition(() => flushSync(update));
      active.current = transition;
      try {
        await transition.ready;
        if (!mounted.current) return;
        const style = getComputedStyle(root);
        const duration = style.getPropertyValue("--dur-theme").trim();
        animation.current = root.animate(
          { clipPath: [`circle(0px at ${x}px ${y}px)`, `circle(${radius}px at ${x}px ${y}px)`] },
          {
            duration: Number.parseFloat(duration) * (duration.endsWith("ms") ? 1 : 1000),
            easing: style.getPropertyValue("--ease-theme").trim(),
            pseudoElement: "::view-transition-new(root)",
          },
        );
        await transition.finished;
      } catch {
        // A skipped snapshot must not cancel the theme update.
        transition.skipTransition();
        await transition.updateCallbackDone.catch(() => {});
      }
    } catch {
      update();
    } finally {
      active.current = null;
      animation.current?.cancel(); animation.current = null;
      pending.current = false;
      root.classList.remove("theme-reveal-active");
    }
  };
}
