"use client";

import { useLayoutEffect, useRef, useState } from "react";
import { ArticleRow } from "@/components/article-feed";
import { useI18n } from "./i18n-provider";
import type { MessageKey } from "@/lib/i18n/messages";
import { SiteHeader } from "@/components/site-header";
import type { Article } from "@/lib/article-contract";

export type PreviewArticle = Article & { previewTopics: string[]; previewContentType: "news" | "paper" };

type Selection = { kind: "all" } | { kind: "topic"; label: string } | { kind: "papers" };

export function FeedPreviewContent({ items }: { items: PreviewArticle[] }) {
  const { messages: m } = useI18n();
  const topicKeys: Record<string, MessageKey> = { "Todos": "all", "IA": "topicAI", "Segurança": "topicSecurity", "Desenvolvimento": "topicDevelopment", "Ciência": "topicScience", "Open source": "topicOpenSource", "Web": "topicWeb" };
  const label = (topic: string) => topicKeys[topic] ? m[topicKeys[topic]] : topic;
  const [selection, setSelection] = useState<Selection>({ kind: "all" });
  const selected = selection.kind === "all" ? "Todos" : selection.kind === "papers" ? "Papers" : selection.label;
  const topics = ["Todos", ...new Set(items.flatMap((item) => item.previewTopics))];
  const visible = selection.kind === "all" ? items : items.filter((item) => selection.kind === "papers" ? item.previewContentType === "paper" : item.previewTopics.includes(selection.label));
  const list = useRef<HTMLUListElement>(null);
  const previousSelection = useRef(selected);

  useLayoutEffect(() => {
    if (previousSelection.current === selected) return;
    previousSelection.current = selected;
    const element = list.current;
    if (!element || window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;
    const tokens = getComputedStyle(document.documentElement);
    const duration = tokens.getPropertyValue("--dur-base").trim();
    const animation = element.animate(
      [{ opacity: 0.65, transform: "translateY(3px)" }, { opacity: 1, transform: "translateY(0)" }],
      { duration: Number.parseFloat(duration) * (duration.endsWith("ms") ? 1 : 1000), easing: tokens.getPropertyValue("--ease-out").trim() },
    );
    return () => animation.cancel();
  }, [selected]);

  return <>
    <SiteHeader active="feed">
      <nav className="feed-topics-nav" aria-label={m.previewNav}>
        {topics.map((topic) => <button key={topic} aria-pressed={selected === topic} onClick={() => setSelection(topic === "Todos" ? { kind: "all" } : { kind: "topic", label: topic })}>{label(topic)}</button>)}
        <button aria-pressed={selection.kind === "papers"} onClick={() => setSelection({ kind: "papers" })}>Papers</button>
      </nav>
    </SiteHeader>
    <main id="main-content" className="feed-main">
    <div className="feed-heading">
      <h1>{selected === "Todos" ? m.publications : label(selected)}</h1>
      <p>{m.feedDescription}</p>
    </div>
    <p className="feed-notice" role="note"><strong>{m.preview}</strong> {m.previewNotice} {m.translationNotice}</p>
    <section className="feed-content" aria-label={m.previewRegion}>
      <p className="sr-only" role="status">{visible.length} {visible.length === 1 ? m.previewCountOne : m.previewCount}</p>
      <ul ref={list} className="article-list">{visible.map((article) => <ArticleRow key={article.id} article={{ ...article, source_name: m.previewSource }} topics={article.previewTopics.map(label)} contentType={article.previewContentType} />)}</ul>
    </section>
    </main>
  </>;
}
