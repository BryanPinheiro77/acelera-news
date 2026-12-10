"use client";

import { useLayoutEffect, useRef, useState } from "react";
import { ArticleRow } from "@/components/article-feed";
import { SiteHeader } from "@/components/site-header";
import type { Article } from "@/lib/article-contract";

export type PreviewArticle = Article & { previewTopics: string[]; previewContentType: "news" | "paper" };

type Selection = { kind: "all" } | { kind: "topic"; label: string } | { kind: "papers" };

export function FeedPreviewContent({ items }: { items: PreviewArticle[] }) {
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
      <nav className="feed-topics-nav" aria-label="Filtrar exemplos por tópico">
        {topics.map((topic) => <button key={topic} aria-pressed={selected === topic} onClick={() => setSelection(topic === "Todos" ? { kind: "all" } : { kind: "topic", label: topic })}>{topic}</button>)}
        <button aria-pressed={selection.kind === "papers"} onClick={() => setSelection({ kind: "papers" })}>Papers</button>
      </nav>
    </SiteHeader>
    <main id="main-content" className="feed-main">
    <div className="feed-heading">
      <h1>{selected === "Todos" ? "Publicações" : selected}</h1>
      <p>Tecnologia do Brasil e do mundo, com acesso à fonte original.</p>
    </div>
    <p className="feed-notice" role="note"><strong>Prévia visual.</strong> Notícias, fontes, datas e tópicos são exemplos fictícios. Os filtros são demonstrativos. Os links usam um domínio de teste. Contas ainda não estão disponíveis.</p>
    <section className="feed-content" aria-label="Demonstração do feed com conteúdo fictício">
      <p className="sr-only" role="status">{visible.length} exemplos neste tópico.</p>
      <ul ref={list} className="article-list">{visible.map((article) => <ArticleRow key={article.id} article={article} topics={article.previewTopics} contentType={article.previewContentType} />)}</ul>
    </section>
    </main>
  </>;
}
