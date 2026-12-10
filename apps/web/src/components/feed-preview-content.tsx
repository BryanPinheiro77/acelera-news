"use client";

import { useState } from "react";
import { ArticleRow } from "@/components/article-feed";
import { SiteHeader } from "@/components/site-header";
import type { Article } from "@/lib/article-contract";

export type PreviewArticle = Article & { previewTopics: string[] };

export function FeedPreviewContent({ items }: { items: PreviewArticle[] }) {
  const [selected, setSelected] = useState("Todos");
  const topics = ["Todos", ...new Set(items.flatMap((item) => item.previewTopics))];
  const visible = selected === "Todos" ? items : items.filter((item) => item.previewTopics.includes(selected));

  return <>
    <SiteHeader active="feed">
      <nav className="feed-topics-nav" aria-label="Filtrar exemplos por tópico">
        {topics.map((topic) => <button key={topic} aria-pressed={selected === topic} onClick={() => setSelected(topic)}>{topic}</button>)}
      </nav>
    </SiteHeader>
    <main id="main-content" className="feed-main">
    <div className="feed-heading">
      <h1>{selected === "Todos" ? "Publicações" : selected}</h1>
      <p>Tecnologia do Brasil e do mundo, com acesso à fonte original.</p>
    </div>
    <p className="feed-notice" role="note"><strong>Prévia visual.</strong> Notícias, fontes, datas e tópicos são exemplos fictícios. Os filtros são demonstrativos; os links usam um domínio de teste. Contas ainda não estão disponíveis.</p>
    <section className="feed-content" aria-label="Demonstração do feed com conteúdo fictício">
      <p className="sr-only" role="status">{visible.length} exemplos neste tópico.</p>
      <ul className="article-list">{visible.map((article) => <ArticleRow key={article.id} article={article} topics={article.previewTopics} />)}</ul>
    </section>
    </main>
  </>;
}
