"use client";

import { useLayoutEffect, useRef, useState, type Ref } from "react";
import { ArticleRow } from "@/components/article-feed";
import { useI18n } from "./i18n-provider";
import type { MessageKey } from "@/lib/i18n/messages";
import { SiteHeader } from "@/components/site-header";
import { selectPreviewText, filterPreviewArticles, type PreviewArticle, type PreviewChoice, type PreviewContentType } from "@/lib/preview-reading";
import { ChevronDownIcon } from "@radix-ui/react-icons";
import { locales } from "@/lib/i18n/locales";

export function FeedPreviewContent({ items }: { items: PreviewArticle[] }) {
  const { locale, messages: m } = useI18n();
  const topicKeys: Record<string, MessageKey> = { "Todos": "all", "IA": "topicAI", "Segurança": "topicSecurity", "Desenvolvimento": "topicDevelopment", "Ciência": "topicScience", "Open source": "topicOpenSource", "Web": "topicWeb" };
  const label = (topic: string) => topicKeys[topic] ? m[topicKeys[topic]] : topic;
  const [topic, setTopic] = useState("");
  const [contentType, setContentType] = useState<PreviewContentType>("all");
  const selected = `${topic}:${contentType}`;
  const topics = [...new Set(items.flatMap((item) => item.previewTopics))];
  const visible = filterPreviewArticles(items, topic, contentType);
  const list = useRef<HTMLUListElement>(null);
  const subject = useRef<HTMLSelectElement>(null);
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
      <nav className="preview-filters" aria-label={m.previewNav}>
        <label className="preview-filter"><span>{m.subject}</span><select ref={subject} value={topic} onChange={(event) => setTopic(event.target.value)}>
          <option value="">{m.allSubjects}</option>
          {topics.map((topic) => <option key={topic} value={topic}>{label(topic)}</option>)}
        </select></label>
        <label className="preview-filter"><span>{m.contentType}</span><select value={contentType} onChange={(event) => setContentType(event.target.value as PreviewContentType)}>
          <option value="all">{m.allTypes}</option><option value="news">{m.news}</option><option value="paper">Papers</option>
        </select></label>
      </nav>
    </SiteHeader>
    <main id="main-content" className="feed-main">
    <div className="feed-heading">
      <h1>{m.publications}</h1>
      <p>{m.feedDescription}</p>
    </div>
    <details className="preview-disclosure"><summary>{m.preview} {m.previewShortNotice}<ChevronDownIcon aria-hidden="true" /></summary><p>{m.previewNotice}</p><p>{m.previewTranslationNotice}</p></details>
    <section className="feed-content" aria-label={m.previewRegion}>
      <p className="sr-only" role="status">{visible.length} {visible.length === 1 ? m.previewCountOne : m.previewCount}</p>
      {visible.length === 0 ? <div className="feed-empty"><h2>{m.previewEmpty}</h2><p>{m.previewEmptyDetail}</p><button className="feed-button" onClick={() => { setTopic(""); setContentType("all"); subject.current?.focus({ preventScroll: true }); }}>{m.clearFilters}</button></div> : null}
      <PreviewPublications key={locale} items={visible} listRef={list} topicLabel={label} />
    </section>
    </main>
  </>;
}

// Locale changes reset the keyed preview subtree. Topic filtering keeps this
// instance mounted, so hidden publications retain their temporary choices.
function PreviewPublications({ items, listRef, topicLabel }: {
  items: PreviewArticle[];
  listRef: Ref<HTMLUListElement>;
  topicLabel: (topic: string) => string;
}) {
  const { locale, messages: m } = useI18n();
  const [choices, setChoices] = useState<Record<number, PreviewChoice>>({});
  const names = new Intl.DisplayNames([locale], { type: "language" });
  const autonyms = { "pt-BR": "Português (Brasil)", en: "English", es: "Español" };

  return <ul ref={listRef} className="article-list">{items.map((article) => {
    const choice = choices[article.id] ?? "platform";
    const display = selectPreviewText(article, locale, choice);
    return <ArticleRow key={article.id} href={`/feed/preview/${article.id}`} article={{ ...article, source_name: m.previewSource }} display={display} topics={article.previewTopics.map(topicLabel)} contentType={article.previewContentType}>
      <div className="article-reading">
        <details className="article-language" onKeyDown={(event) => {
          if (event.key !== "Escape") return;
          event.preventDefault();
          event.currentTarget.open = false;
          event.currentTarget.querySelector("summary")?.focus();
        }}>
          <summary aria-label={`${m.readingLanguage}: ${names.of(display.language)}`}>{m.readingLanguage}: {names.of(display.language)}<ChevronDownIcon aria-hidden="true" /></summary>
          <div className="article-language-options" role="group" aria-label={m.readingLanguage}>
            <p className="article-meta">{m.originalLanguage}: {names.of(article.original_language)}</p>
            {(["platform", "original", ...locales] as const).map((option) => <button key={option} type="button" aria-pressed={choice === option} lang={option === "platform" || option === "original" ? locale : option} onClick={(event) => {
              setChoices((current) => ({ ...current, [article.id]: option }));
              const details = event.currentTarget.closest("details");
              if (details) { details.open = false; details.querySelector("summary")?.focus(); }
            }}>{option === "platform" ? `${m.usePlatformLanguage} (${names.of(locale)})` : option === "original" ? m.viewOriginal : autonyms[option]}</button>)}
          </div>
        </details>
        <p className="article-reading-status">{display.demonstrationTranslation ? m.demoTranslation : m.originalReading}</p>
      </div>
    </ArticleRow>;
  })}</ul>;
}
