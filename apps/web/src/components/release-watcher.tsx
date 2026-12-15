"use client";

import { useEffect } from "react";
import { HIDDEN_BEFORE_CHECK_MS, RECHECK_WHILE_HIDDEN_MS, isNewRelease, safeToReload, saveRestore, takeRestore } from "@/lib/release-watch";

const BUILT = process.env.NEXT_PUBLIC_RELEASE ?? "";

// Reloads a hidden tab into a newer release and restores the reading position
// when the reader comes back (ADR 0046). Development builds have no release.
export function ReleaseWatcher() {
  useEffect(() => {
    if (!BUILT) return;
    const y = takeRestore(window.sessionStorage, window.location.href, Date.now());
    if (y !== null) requestAnimationFrame(() => window.scrollTo({ top: y, behavior: "instant" }));
    let timer: number | undefined;
    const check = async () => {
      timer = undefined;
      if (document.visibilityState !== "hidden") return;
      try {
        const response = await fetch("/api/release", { cache: "no-store", signal: AbortSignal.timeout(5000) });
        const body: { release?: unknown } = response.ok ? await response.json() : {};
        const focused = document.activeElement as (Element & { value?: string }) | null;
        if (document.visibilityState === "hidden" && isNewRelease(BUILT, body.release) && safeToReload(focused)) {
          saveRestore(window.sessionStorage, window.location.href, window.scrollY, Date.now());
          window.location.reload();
          return;
        }
      } catch {}
      if (document.visibilityState === "hidden") timer = window.setTimeout(() => void check(), RECHECK_WHILE_HIDDEN_MS);
    };
    const onVisibility = () => {
      if (timer !== undefined) window.clearTimeout(timer);
      timer = document.visibilityState === "hidden" ? window.setTimeout(() => void check(), HIDDEN_BEFORE_CHECK_MS) : undefined;
    };
    document.addEventListener("visibilitychange", onVisibility);
    return () => {
      document.removeEventListener("visibilitychange", onVisibility);
      if (timer !== undefined) window.clearTimeout(timer);
    };
  }, []);
  return null;
}
