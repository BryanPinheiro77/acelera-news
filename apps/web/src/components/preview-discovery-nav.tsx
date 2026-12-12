"use client";

import { useEffect, useId, useLayoutEffect, useRef, useState } from "react";
import { CheckIcon, ChevronDownIcon, Cross2Icon } from "@radix-ui/react-icons";
import { createSpring, play, springs } from "@usefluid/motion";
import { useReducedMotion } from "@usefluid/motion/react";
import { useI18n } from "./i18n-provider";
import { previewTopics, type PreviewArea, type PreviewTopic } from "@/lib/preview-discovery";
import styles from "./preview-discovery-nav.module.css";

export function PreviewDiscoveryNav({ area, topics, onArea, onTopics }: {
  area: PreviewArea;
  topics: readonly PreviewTopic[];
  onArea: (area: PreviewArea) => void;
  onTopics: (topics: PreviewTopic[]) => void;
}) {
  const { messages: m } = useI18n();
  const [expanded, setExpanded] = useState<PreviewArea | null>(null);
  const root = useRef<HTMLElement>(null);
  const panel = useRef<HTMLDivElement>(null);
  const trigger = useRef<HTMLButtonElement | null>(null);
  const activationPointer = useRef("");
  const id = useId();
  const reduced = useReducedMotion();
  const motion = useRef<ReturnType<typeof createSpring> | null>(null);
  const open = expanded !== null;

  useLayoutEffect(() => {
    const element = panel.current;
    if (!element) return;
    const spring = motion.current ??= createSpring(0, springs.firm);
    const apply = () => {
      element.style.transform = `translateY(${(1 - spring.value) * -4}px)`;
    };
    spring.target = open ? 1 : 0;
    if (reduced || !open) {
      spring.jump(spring.target);
      apply();
      return;
    }
    return play((dt) => {
      const moving = spring.step(dt);
      apply();
      return moving;
    });
  }, [open, reduced]);

  useEffect(() => {
    if (!open) return;
    const dismiss = (event: PointerEvent) => {
      if (event.target instanceof Node && !root.current?.contains(event.target)) setExpanded(null);
    };
    const escape = (event: KeyboardEvent) => {
      if (event.key !== "Escape") return;
      event.preventDefault();
      if (panel.current?.contains(document.activeElement)) trigger.current?.focus();
      setExpanded(null);
    };
    const leave = (event: PointerEvent) => {
      if (event.pointerType === "mouse" && !root.current?.querySelector(":focus-visible")) setExpanded(null);
    };
    // The panel and the header padding form one pointer region, with no gap.
    const header = root.current?.closest("header");
    document.addEventListener("pointerdown", dismiss);
    document.addEventListener("keydown", escape);
    header?.addEventListener("pointerleave", leave);
    return () => {
      document.removeEventListener("pointerdown", dismiss);
      document.removeEventListener("keydown", escape);
      header?.removeEventListener("pointerleave", leave);
    };
  }, [open]);

  const close = () => { setExpanded(null); trigger.current?.focus(); };

  return <nav ref={root} className={styles.nav} aria-label={m.previewNav}
    onBlur={(event) => { if (!event.currentTarget.contains(event.relatedTarget)) setExpanded(null); }}>
    <div className={styles.destinations}>
      {(["news", "papers"] as const).map((destination) => <button key={destination} type="button"
        className={styles.destination} aria-pressed={area === destination}
        aria-expanded={expanded === destination} aria-controls={id}
        onPointerDown={(event) => { activationPointer.current = event.pointerType; }}
        onPointerEnter={(event) => {
          if (event.pointerType !== "mouse" || !window.matchMedia("(hover: hover) and (pointer: fine)").matches) return;
          trigger.current = event.currentTarget;
          setExpanded(destination);
        }}
        onClick={(event) => {
          trigger.current = event.currentTarget;
          onArea(destination);
          const mouseClick = event.detail > 0 && activationPointer.current === "mouse";
          activationPointer.current = "";
          setExpanded((current) => !mouseClick && current === destination ? null : destination);
        }}>
        {destination === "news" ? m.news : m.papers}
        {area === destination && topics.length > 0 && <span className={styles.count}>({topics.length})</span>}
        <ChevronDownIcon aria-hidden="true" className={styles.chevron} />
      </button>)}
    </div>
    <div ref={panel} id={id} className={styles.panel} hidden={!open}>
      <div className={styles.panelHeading}>
        <p>{expanded === "papers" ? m.papers : m.news} · {m.selectTopics}</p>
        <button type="button" className={styles.close} onClick={close} aria-label={m.closeTopics}><Cross2Icon aria-hidden="true" /></button>
      </div>
      <div className={styles.topics} role="group" aria-label={m.selectTopics}>
        <button type="button" aria-pressed={topics.length === 0} onClick={() => { if (expanded) onArea(expanded); onTopics([]); }}>
          {m.all}<CheckIcon aria-hidden="true" />
        </button>
        {previewTopics.map((topic) => <button key={topic.id} type="button" aria-pressed={topics.includes(topic.id)}
          onClick={() => {
            if (expanded) onArea(expanded);
            onTopics(topics.includes(topic.id) ? topics.filter((id) => id !== topic.id) : [...topics, topic.id]);
          }}>
          {m[topic.message]}<CheckIcon aria-hidden="true" />
        </button>)}
      </div>
      <p className={styles.hint}>{m.anyTopicHint}</p>
    </div>
  </nav>;
}
