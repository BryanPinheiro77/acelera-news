"use client";

import { useEffect } from "react";
import { useI18n } from "./i18n-provider";
import { BOUNCE, DAMPING, MAX_SPRING_STEPS, SPRING_STEP_SECONDS, STIFFNESS } from "./landing-walkthrough-motion";

// Scroll (in viewport heights) that turns one page.
const TURN_SCROLL = 0.55;

// Phone mode: an open spread is too narrow to read, so the paper shows one
// page at a time. It stays pinned while the reader scrolls, and each page turns
// over its left edge onto the next, moved by the same spring as the desktop
// book. Reduced motion, wider screens, short viewports and no script keep the
// pages stacked.
export function LandingWalkthroughFlip() {
  const { locale } = useI18n();
  useEffect(() => {
    const root = document.querySelector<HTMLElement>(".landing-walkthrough");
    const intro = root?.querySelector<HTMLElement>(".walkthrough-intro");
    const book = root?.querySelector<HTMLElement>(".paper-book");
    const pages = Array.from(book?.querySelectorAll<HTMLElement>(".paper-page") ?? []);
    if (!root || !intro || !book || pages.length < 2) return;
    const narrow = matchMedia("(max-width: 700px)");
    const reduced = matchMedia("(prefers-reduced-motion: reduce)");
    // The last page is never turned.
    const sheets = pages.slice(0, -1).map((page) => ({ page, turn: 0, velocity: 0, target: 0 }));
    let frame = 0;
    let last = 0;
    let top = 0;

    function render() {
      for (const { page, turn } of sheets) page.style.setProperty("--turn", turn.toFixed(4));
    }
    function readTargets() {
      // Distance scrolled since the paper was pinned, as pages turned.
      const pinned = top - intro!.getBoundingClientRect().bottom;
      const progress = Math.min(1, Math.max(0, pinned / (innerHeight * TURN_SCROLL * sheets.length))) * sheets.length;
      sheets.forEach((sheet, index) => {
        const linear = Math.min(1, Math.max(0, (progress - index - 0.2) / 0.6));
        sheet.target = linear * linear * (3 - 2 * linear);
      });
    }
    function tick(now: number) {
      frame = 0;
      if (!root!.hasAttribute("data-paper-flip")) return;
      const elapsed = last ? Math.min(MAX_SPRING_STEPS * SPRING_STEP_SECONDS, Math.max(0, (now - last) / 1000)) : SPRING_STEP_SECONDS;
      const steps = Math.min(MAX_SPRING_STEPS, Math.max(1, Math.ceil(elapsed / SPRING_STEP_SECONDS)));
      const dt = elapsed / steps;
      last = now;
      readTargets();
      for (let step = 0; step < steps; step++) {
        for (const sheet of sheets) {
          sheet.velocity += (STIFFNESS * (sheet.target - sheet.turn) - DAMPING * sheet.velocity) * dt;
          sheet.turn += sheet.velocity * dt;
          if (sheet.turn > 1) { sheet.turn = 1; sheet.velocity = -Math.abs(sheet.velocity) * BOUNCE; }
          if (sheet.turn < 0) { sheet.turn = 0; sheet.velocity = Math.abs(sheet.velocity) * BOUNCE; }
        }
      }
      const settled = sheets.every(({ turn, velocity, target }) => Math.abs(velocity) < 0.002 && Math.abs(turn - target) < 0.0005);
      if (settled || document.visibilityState !== "visible") {
        for (const sheet of sheets) { sheet.turn = sheet.target; sheet.velocity = 0; }
        render(); last = 0;
        return;
      }
      render();
      frame = requestAnimationFrame(tick);
    }
    function schedule() {
      if (!frame && root!.hasAttribute("data-paper-flip")) frame = requestAnimationFrame(tick);
    }
    function clear() {
      cancelAnimationFrame(frame); frame = 0; last = 0;
      root!.removeAttribute("data-paper-flip");
      for (const name of ["--flip-height", "--flip-top", "--flip-turns"]) root!.style.removeProperty(name);
      for (const page of pages) { page.style.removeProperty("--turn"); page.style.removeProperty("--flip-z"); }
      for (const sheet of sheets) sheet.turn = sheet.velocity = sheet.target = 0;
    }
    function measure() {
      clear();
      if (!narrow.matches || reduced.matches) return;
      root!.setAttribute("data-paper-flip", "");
      // Pages are stacked absolutely at their own height; all take the tallest.
      const height = Math.max(...pages.map((page) => page.offsetHeight));
      if (height + 32 > innerHeight) { clear(); return; }
      top = Math.max(16, (innerHeight - height) / 2);
      root!.style.setProperty("--flip-height", height + "px");
      root!.style.setProperty("--flip-top", top + "px");
      root!.style.setProperty("--flip-turns", String(sheets.length * TURN_SCROLL * 100));
      pages.forEach((page, index) => page.style.setProperty("--flip-z", String(pages.length - index)));
      // Jump to the current position without animating through earlier pages.
      readTargets();
      for (const sheet of sheets) { sheet.turn = sheet.target; sheet.velocity = 0; }
      render();
    }
    function visibilityChanged() { last = 0; if (document.visibilityState === "visible") schedule(); }
    measure();
    void document.fonts.ready.then(measure);
    window.addEventListener("scroll", schedule, { passive: true });
    window.addEventListener("resize", measure);
    narrow.addEventListener("change", measure);
    reduced.addEventListener("change", measure);
    document.addEventListener("visibilitychange", visibilityChanged);
    return () => {
      clear();
      window.removeEventListener("scroll", schedule);
      window.removeEventListener("resize", measure);
      narrow.removeEventListener("change", measure);
      reduced.removeEventListener("change", measure);
      document.removeEventListener("visibilitychange", visibilityChanged);
    };
  }, [locale]);
  return null;
}
