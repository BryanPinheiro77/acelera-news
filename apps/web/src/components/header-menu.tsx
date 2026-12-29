"use client";

import { useEffect, useRef, type ReactNode, type RefObject } from "react";

function fitPanel(element: HTMLDetailsElement | null) {
  const panel = element?.querySelector<HTMLElement>(".header-menu-panel");
  if (!element?.open || !panel) return;
  panel.style.removeProperty("translate");
  const rect = panel.getBoundingClientRect();
  const margin = 16;
  // The panel anchors to its own button, which is not always the rightmost
  // control; shift it back inside the viewport when it would overflow.
  const shift = rect.left < margin ? margin - rect.left : Math.min(0, window.innerWidth - margin - rect.right);
  if (shift) panel.style.setProperty("translate", `${shift}px 0`);
  const available = Math.max(0, window.innerHeight - rect.top - margin);
  panel.style.setProperty("--menu-available-height", `${available}px`);
}

/**
 * A header disclosure (issue #214): closes on Escape, on a pointer or focus
 * outside, and keeps its panel within the viewport.
 */
export function HeaderMenu({ className, label, summary, children, keepOpen }: {
  className: string;
  label: string;
  summary: ReactNode;
  children: ReactNode;
  /** Keeps the menu open while it waits on its own action. */
  keepOpen?: RefObject<boolean>;
}) {
  const details = useRef<HTMLDetailsElement>(null);

  useEffect(() => {
    const element = details.current;
    const resize = () => fitPanel(element);
    function closeOutside(event: PointerEvent | FocusEvent) {
      if (element?.open && event.target instanceof Node && !element.contains(event.target) && !keepOpen?.current) element.open = false;
    }
    window.addEventListener("resize", resize);
    document.addEventListener("pointerdown", closeOutside);
    document.addEventListener("focusin", closeOutside);
    return () => {
      window.removeEventListener("resize", resize);
      document.removeEventListener("pointerdown", closeOutside);
      document.removeEventListener("focusin", closeOutside);
    };
  }, [keepOpen]);

  return <details className={`header-menu ${className}`} ref={details} onToggle={(event) => fitPanel(event.currentTarget)} onKeyDown={(event) => {
    const element = event.currentTarget;
    if (event.key === "Escape" && element.open) {
      element.open = false;
      element.querySelector("summary")?.focus();
    }
  }}>
    <summary title={label} aria-label={label}>{summary}</summary>
    <div className="header-menu-panel" data-lenis-prevent>{children}</div>
  </details>;
}
