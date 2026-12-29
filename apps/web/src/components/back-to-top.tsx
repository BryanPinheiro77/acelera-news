"use client";

import { useEffect, useState } from "react";
import { ArrowUpIcon } from "@radix-ui/react-icons";
import { useI18n } from "./i18n-provider";

// Appears once the reader is well into a long list; returns to the heading.
export function BackToTop({ target }: { target: string }) {
  const { messages: m } = useI18n();
  const [visible, setVisible] = useState(false);
  useEffect(() => {
    let frame = 0;
    const update = () => { frame = 0; setVisible(window.scrollY > window.innerHeight * 1.5); };
    const schedule = () => { frame ||= requestAnimationFrame(update); };
    update();
    window.addEventListener("scroll", schedule, { passive: true });
    window.addEventListener("resize", schedule);
    return () => {
      cancelAnimationFrame(frame);
      window.removeEventListener("scroll", schedule);
      window.removeEventListener("resize", schedule);
    };
  }, []);
  return <button type="button" className="back-to-top" data-visible={visible} tabIndex={visible ? 0 : -1} aria-hidden={!visible}
    onClick={() => {
      const reduced = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
      window.scrollTo({ top: 0, behavior: reduced ? "auto" : "smooth" });
      document.getElementById(target)?.focus({ preventScroll: true });
    }}>
    <ArrowUpIcon aria-hidden="true" /><span>{m.backToTop}</span>
  </button>;
}
