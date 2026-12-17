"use client";

import { useEffect } from "react";
import Lenis from "lenis";
import "lenis/dist/lenis.css";

// Inertial wheel scrolling for the landing only, matching bryandev.com.br.
// Touch devices, narrow viewports and reduced motion keep native scrolling.
export function LandingSmoothScroll() {
  useEffect(() => {
    const desktop = matchMedia("(min-width: 768px)");
    const reduced = matchMedia("(prefers-reduced-motion: reduce)");
    let lenis: Lenis | null = null;
    function configure() {
      lenis?.destroy(); lenis = null;
      if (desktop.matches && !reduced.matches) lenis = new Lenis({ lerp: 0.1, smoothWheel: true, autoRaf: true });
    }
    // In-page links glide too, then hand focus to the target like a native jump.
    function anchorClicked(event: MouseEvent) {
      if (!lenis || event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
      const link = event.target instanceof Element ? event.target.closest<HTMLAnchorElement>('a[href^="#"]') : null;
      const target = link && link.hash.length > 1 ? document.getElementById(decodeURIComponent(link.hash.slice(1))) : null;
      if (!link || !target) return;
      event.preventDefault();
      lenis.scrollTo(target, { onComplete: () => {
        if (!target.hasAttribute("tabindex")) {
          target.setAttribute("tabindex", "-1");
          target.addEventListener("blur", () => target.removeAttribute("tabindex"), { once: true });
        }
        target.focus({ preventScroll: true });
        history.replaceState(history.state, "", link.hash);
      } });
    }
    configure();
    desktop.addEventListener("change", configure);
    reduced.addEventListener("change", configure);
    document.addEventListener("click", anchorClicked);
    return () => {
      desktop.removeEventListener("change", configure);
      reduced.removeEventListener("change", configure);
      document.removeEventListener("click", anchorClicked);
      lenis?.destroy();
    };
  }, []);
  return null;
}
