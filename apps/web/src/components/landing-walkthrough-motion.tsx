"use client";

import { useEffect } from "react";
import { useI18n } from "./i18n-provider";

// Keep the curve on touch devices with fewer cloned strips to paint.
const STRIPS_FINE = 10;
const STRIPS_TOUCH = 6;
// Underdamped spring: a released sheet falls past the fold on its own and
// lands with a small bounce instead of tracking the scrollbar rigidly.
export const STIFFNESS = 55;
export const DAMPING = 8.5;
export const BOUNCE = 0.28;
const MAX_CURL = 65;
export const SPRING_STEP_SECONDS = 1 / 60;
export const MAX_SPRING_STEPS = 15;

// Book mode: the newspaper stays pinned while its track scrolls past. Scroll
// progress sets each sheet's target; a spring moves the sheet, and while it
// moves a sliced copy bends along its width (more when turned faster).
// Narrow or short viewports and reduced motion keep the flat pages; phones
// turn single pages instead (landing-walkthrough-flip).
export function LandingWalkthroughMotion() {
  const { locale } = useI18n();
  useEffect(() => {
    const root = document.querySelector<HTMLElement>(".landing-walkthrough");
    const track = root?.querySelector<HTMLElement>(".paper-track");
    const stage = root?.querySelector<HTMLElement>(".paper-stage");
    const book = root?.querySelector<HTMLElement>(".paper-book");
    const leaves = Array.from(root?.querySelectorAll<HTMLElement>(".paper-leaf") ?? []);
    if (!root || !track || !stage || !book || leaves.length === 0) return;
    const preference = matchMedia("(prefers-reduced-motion: reduce)");
    const sheets = leaves.map((leaf) => ({ leaf, turn: 0, velocity: 0, target: 0, strips: [] as HTMLElement[], curl: undefined as HTMLElement | undefined }));
    let frame = 0;
    let last = 0;
    let disposed = false;

    // The bending copy: nested strips, each hinged on the previous one's free
    // edge. Every strip shows its slice of the front page and, mirrored, of the
    // back page. Copies are hidden from assistive technology.
    const strips = matchMedia("(pointer: coarse)").matches ? STRIPS_TOUCH : STRIPS_FINE;
    book.style.setProperty("--strip-count", String(strips));
    // Prepare copies near the paper; an earlier turn builds them on demand.
    function buildCurl(sheet: (typeof sheets)[number]) {
      const [front, back] = Array.from(sheet.leaf.querySelectorAll<HTMLElement>(":scope > .paper-page"));
      const curl = document.createElement("div");
      curl.className = "paper-curl";
      curl.setAttribute("aria-hidden", "true");
      curl.inert = true;
      let parent: HTMLElement = curl;
      for (let index = 0; index < strips; index++) {
        const strip = document.createElement("div");
        strip.className = "paper-strip";
        for (const [face, source, offset] of [["front", front, index], ["back", back, strips - 1 - index]] as const) {
          const side = document.createElement("div");
          side.className = `paper-strip-face paper-strip-${face}`;
          const copy = source.cloneNode(true) as HTMLElement;
          copy.removeAttribute("id");
          copy.querySelectorAll("[id]").forEach((node) => node.removeAttribute("id"));
          copy.style.setProperty("--strip-offset", String(offset));
          side.append(copy);
          strip.append(side);
        }
        parent.append(strip);
        sheet.strips.push(strip);
        parent = strip;
      }
      sheet.leaf.append(curl);
      sheet.curl = curl;
    }
    // Build the copies while the browser is idle, one sheet per idle period, so
    // the first turn does not pay for cloning. Turning earlier builds on demand.
    let idle = 0;
    const whenIdle = (task: () => void) => typeof requestIdleCallback === "function" ? requestIdleCallback(task, { timeout: 1500 }) : window.setTimeout(task, 200);
    const cancelIdle = (id: number) => typeof cancelIdleCallback === "function" ? cancelIdleCallback(id) : window.clearTimeout(id);
    function prepareCurls() {
      cancelIdle(idle); idle = 0;
      if (disposed) return;
      const next = sheets.find((sheet) => !sheet.curl);
      if (!next || !root!.hasAttribute("data-paper-book")) return;
      idle = whenIdle(() => { idle = 0; if (!disposed && !next.curl && root!.hasAttribute("data-paper-book")) buildCurl(next); prepareCurls(); });
    }
    function clearCurls() {
      cancelIdle(idle); idle = 0;
      for (const sheet of sheets) { sheet.curl?.remove(); sheet.curl = undefined; sheet.strips = []; }
    }

    function render() {
      sheets.forEach((sheet, index) => {
        const { leaf, turn, velocity } = sheet;
        const resting = Math.abs(velocity) < 0.002 && (turn <= 0.0005 || turn >= 0.9995);
        leaf.toggleAttribute("data-curling", !resting);
        // Explicit paint selection avoids WebKit showing a mirrored rear face.
        leaf.dataset.paperFace = turn > 0.5 ? "back" : "front";
        leaf.style.setProperty("--turn", (resting ? Math.round(turn) : turn).toFixed(4));
        leaf.style.setProperty("--leaf-z", String(turn > 0.5 ? 20 + index : 10 - index));
        if (resting) return;
        if (!sheet.curl) buildCurl(sheet);
        // Paper lags behind the hand: the free edge leads, bending most mid-turn
        // and more when the sheet is moving quickly.
        const angle = turn * 180;
        const bend = (MAX_CURL + Math.min(40, Math.abs(velocity) * 14)) * Math.sin(Math.PI * Math.min(1, Math.max(0, turn)));
        // Neither end of the sheet may pass through the table.
        const curl = Math.max(0, Math.min(bend, 2 * angle, 2 * (180 - angle)));
        const base = angle - curl / 2;
        const weights = sheet.strips.map((_, at) => at ** 1.4);
        const total = weights.reduce((sum, weight) => sum + weight, 0) || 1;
        let absolute = base;
        // Light falls from the reader: paper darkens as it stands edge-on. Each
        // strip blends from its neighbour's shade so the bend reads as smooth.
        const shade = (degrees: number) => (0.42 * Math.abs(Math.sin((degrees * Math.PI) / 180))).toFixed(3);
        sheet.strips.forEach((strip, at) => {
          const step = at === 0 ? base : (curl * weights[at]) / total;
          const from = absolute;
          if (at > 0) absolute += step;
          strip.style.transform = `rotateY(${(-step).toFixed(3)}deg)`;
          strip.style.setProperty("--light-from", shade(at === 0 ? absolute : from));
          strip.style.setProperty("--light", shade(absolute));
        });
      });
      // The sheet in the air shades whichever half it hangs over.
      let left = 0, right = 0;
      for (const { turn } of sheets) {
        const lift = Math.sin(Math.PI * Math.min(1, Math.max(0, turn)));
        if (turn < 0.5) right = Math.max(right, lift); else left = Math.max(left, lift);
      }
      book!.style.setProperty("--cast-left", left.toFixed(3));
      book!.style.setProperty("--cast-right", right.toFixed(3));
      // Folded, the front page sits centred; the paper slides over as it opens.
      book!.style.setProperty("--open", Math.min(1, Math.max(0, sheets[0].turn)).toFixed(4));
    }

    function readTargets() {
      const travel = track!.offsetHeight - stage!.offsetHeight;
      const top = Number.parseFloat(root!.style.getPropertyValue("--paper-top")) || 0;
      const progress = travel > 0 ? Math.min(1, Math.max(0, (top - track!.getBoundingClientRect().top) / travel)) * sheets.length : 0;
      sheets.forEach((sheet, index) => {
        // Each sheet is released through the middle of its share of the scroll.
        const linear = Math.min(1, Math.max(0, (progress - index - 0.2) / 0.6));
        sheet.target = linear * linear * (3 - 2 * linear);
      });
    }
    function settled() {
      return sheets.every(({ turn, velocity, target }) => Math.abs(velocity) < 0.002 && Math.abs(turn - target) < 0.0005);
    }
    function tick(now: number) {
      frame = 0;
      if (!root!.hasAttribute("data-paper-book")) return;
      // Consume elapsed time even at low frame rates, in stable substeps.
      // Catch up at most 250ms per frame; paint only after all substeps.
      const elapsed = last ? Math.min(MAX_SPRING_STEPS * SPRING_STEP_SECONDS, Math.max(0, (now - last) / 1000)) : SPRING_STEP_SECONDS;
      const steps = Math.min(MAX_SPRING_STEPS, Math.max(1, Math.ceil(elapsed / SPRING_STEP_SECONDS)));
      const dt = elapsed / steps;
      last = now;
      readTargets();
      for (let step = 0; step < steps; step++) {
        for (const sheet of sheets) {
          sheet.velocity += (STIFFNESS * (sheet.target - sheet.turn) - DAMPING * sheet.velocity) * dt;
          sheet.turn += sheet.velocity * dt;
          // The table and the stack below stop the sheet; it rebounds a little.
          if (sheet.turn > 1) { sheet.turn = 1; sheet.velocity = -Math.abs(sheet.velocity) * BOUNCE; }
          if (sheet.turn < 0) { sheet.turn = 0; sheet.velocity = Math.abs(sheet.velocity) * BOUNCE; }
        }
      }
      if (settled() || document.visibilityState !== "visible") {
        for (const sheet of sheets) { sheet.turn = sheet.target; sheet.velocity = 0; }
        render(); last = 0;
        root!.setAttribute("data-paper-settled", "");
        return;
      }
      render();
      frame = requestAnimationFrame(tick);
    }
    function schedule() {
      if (frame || !root!.hasAttribute("data-paper-book")) return;
      root!.removeAttribute("data-paper-settled");
      frame = requestAnimationFrame(tick);
    }
    function clear() {
      cancelAnimationFrame(frame); frame = 0; last = 0;
      for (const sheet of sheets) {
        sheet.turn = sheet.velocity = sheet.target = 0;
        for (const name of ["--turn", "--leaf-z"]) sheet.leaf.style.removeProperty(name);
        sheet.leaf.removeAttribute("data-curling");
        sheet.leaf.removeAttribute("data-paper-face");
      }
      for (const name of ["--cast-left", "--cast-right", "--open", "--page-width"]) book!.style.removeProperty(name);
      clearCurls();
    }
    function measure() {
      if (disposed) return;
      if (preference.matches || innerWidth <= 700 || innerHeight < 620) {
        root!.removeAttribute("data-paper-book"); root!.removeAttribute("data-paper-settled"); clear(); return;
      }
      root!.setAttribute("data-paper-book", "");
      const height = stage!.offsetHeight;
      // The pinned heading and paper must fit the viewport together.
      if (height + 32 > innerHeight) {
        root!.removeAttribute("data-paper-book"); root!.removeAttribute("data-paper-settled"); clear(); return;
      }
      book!.style.setProperty("--page-width", book!.offsetWidth / 2 + "px");
      root!.style.setProperty("--paper-stage-height", height + "px");
      root!.style.setProperty("--paper-top", Math.max(16, (innerHeight - height) / 2) + "px");
      // Jump to the current position without animating through earlier pages.
      readTargets();
      for (const sheet of sheets) { sheet.turn = sheet.target; sheet.velocity = 0; }
      render();
      root!.setAttribute("data-paper-settled", "");
      if (near) prepareCurls();
    }
    // Prepare the copies once the paper is about a screen away.
    let near = false;
    const approach = typeof IntersectionObserver === "undefined" ? undefined : new IntersectionObserver(([entry]) => {
      near = entry.isIntersecting;
      if (near) prepareCurls();
    }, { rootMargin: "100% 0px" });
    approach?.observe(track);
    function visibilityChanged() { last = 0; if (document.visibilityState === "visible") schedule(); }
    measure();
    void document.fonts.ready.then(measure);
    window.addEventListener("scroll", schedule, { passive: true });
    window.addEventListener("resize", measure);
    preference.addEventListener("change", measure);
    document.addEventListener("visibilitychange", visibilityChanged);
    root.setAttribute("data-paper-motion", "ready");
    return () => {
      approach?.disconnect();
      disposed = true;
      clear();
      book.style.removeProperty("--strip-count");
      for (const name of ["data-paper-book", "data-paper-motion", "data-paper-settled"]) root.removeAttribute(name);
      root.style.removeProperty("--paper-stage-height"); root.style.removeProperty("--paper-top");
      window.removeEventListener("scroll", schedule);
      window.removeEventListener("resize", measure);
      preference.removeEventListener("change", measure);
      document.removeEventListener("visibilitychange", visibilityChanged);
    };
  }, [locale]);
  return null;
}
