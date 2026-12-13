"use client";

import Link from "next/link";
import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { useI18n } from "./i18n-provider";
import { ArrowTopRightIcon } from "@radix-ui/react-icons";
import { parseArticlePage, type Article, type ArticlePage } from "@/lib/article-contract";
import { fetchArticleWindow, sameArticles } from "@/lib/feed-refresh";
import { useReadingPreferences } from "./reading-preferences";

function ArticleDate({ value, label }: { value: string | null; label: string }) {
  const { locale } = useI18n();
  if (!value) return null;
  return <span>{label} <time dateTime={value}>{new Intl.DateTimeFormat(locale, { dateStyle: "medium", timeZone: "UTC" }).format(new Date(value))}</time></span>;
}

export function ArticleFeed() {
  const { locale, messages: m } = useI18n();
  const { feedNavigation } = useReadingPreferences();
  const [page, setPage] = useState<ArticlePage | null>(null);
  const [busy, setBusy] = useState(true);
  const [failed, setFailed] = useState(false);
  const [attempt, setAttempt] = useState(0);
  const [canStartLatest, setCanStartLatest] = useState(false);
  const [update, setUpdate] = useState<ArticlePage | null>(null);
  const [refreshFailed, setRefreshFailed] = useState(false);
  const pending = useRef<AbortController | null>(null);
  const scrollAnchor = useRef<{ id: string; top: number; fallbackY: number; focus: boolean } | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    pending.current = controller;
    async function load() {
      const saved = feedNavigation.read(locale);
      try {
        // Retain only navigation geometry. Returned rows must pass Go's
        // publication filter again before they can be displayed.
        const result = await fetchArticleWindow(saved?.minimumId ?? null, AbortSignal.any([controller.signal, AbortSignal.timeout(8000)]));
        if (!controller.signal.aborted) {
          if (saved) scrollAnchor.current = saved;
          feedNavigation.clear();
          setCanStartLatest(false);
          setPage(result); setFailed(false);
        }
      } catch {
        if (!controller.signal.aborted) { setFailed(true); setCanStartLatest(saved !== null); }
      } finally {
        if (!controller.signal.aborted) { setBusy(false); pending.current = null; }
      }
    }
    void load();
    return () => { controller.abort(); pending.current?.abort(); };
  }, [attempt, locale, feedNavigation]);

  useEffect(() => {
    if (!page) return;
    let controller: AbortController | null = null;
    let lastCheck = Date.now();
    async function check() {
      if (document.visibilityState !== "visible" || pending.current || Date.now() - lastCheck < 60000) return;
      lastCheck = Date.now();
      controller = new AbortController();
      const active = controller;
      pending.current = active;
      try {
        const result = await fetchArticleWindow(page!.items.at(-1)?.id ?? null, AbortSignal.any([active.signal, AbortSignal.timeout(8000)]));
        if (!active.signal.aborted) {
          setRefreshFailed(false);
          setUpdate(sameArticles(page!, result) ? null : result);
        }
      } catch {
        if (!active.signal.aborted) setRefreshFailed(true);
      } finally {
        if (pending.current === active) pending.current = null;
        controller = null;
      }
    }
    function visibilityChanged() {
      if (document.visibilityState !== "visible") {
        controller?.abort();
      } else void check();
    }
    const timer = window.setInterval(() => void check(), 60000);
    document.addEventListener("visibilitychange", visibilityChanged);
    return () => {
      window.clearInterval(timer);
      document.removeEventListener("visibilitychange", visibilityChanged);
      controller?.abort();
    };
  }, [page]);

  useLayoutEffect(() => {
    const anchor = scrollAnchor.current;
    if (!anchor) return;
    const element = document.getElementById(anchor.id);
    const top = element ? window.scrollY + element.getBoundingClientRect().top - anchor.top : anchor.fallbackY;
    window.scrollTo({ top, behavior: "instant" });
    if (anchor.focus) ((element?.querySelector("a") ?? document.getElementById("feed-title")) as HTMLElement | null)?.focus({ preventScroll: true });
    scrollAnchor.current = null;
  }, [page]);

  function rememberPosition(retained?: Set<string>, focus = false) {
    const rows = Array.from(document.querySelectorAll<HTMLElement>(".article-row"));
    const anchor = rows.find((row) => row.getBoundingClientRect().bottom > 0 && (!retained || retained.has(row.id)));
    scrollAnchor.current = { id: anchor?.id ?? "", top: anchor?.getBoundingClientRect().top ?? 0, fallbackY: window.scrollY, focus };
  }

  function applyUpdate() {
    if (!update || busy) return;
    pending.current?.abort();
    const retained = new Set(update.items.map((item) => `article-${item.id}`));
    rememberPosition(retained, true);
    setPage(update);
    setUpdate(null);
    setFailed(false);
  }

  async function loadMore() {
    if (!page?.next_before || busy) return;
    pending.current?.abort();
    const controller = new AbortController();
    pending.current = controller;
    setBusy(true);
    setFailed(false);
    setUpdate(null);
    try {
      const response = await fetch(`/api/articles?before=${encodeURIComponent(page.next_before)}`, {
        cache: "no-store", signal: AbortSignal.any([controller.signal, AbortSignal.timeout(8000)]),
      });
      if (!response.ok) throw new Error("Articles unavailable");
      const result = parseArticlePage(await response.json());
      if (!controller.signal.aborted) setPage((current) => {
        const existing = new Set(current?.items.map((item) => item.id));
        return { items: [...(current?.items ?? []), ...result.items.filter((item) => !existing.has(item.id))], next_before: result.next_before };
      });
    } catch {
      if (!controller.signal.aborted) setFailed(true);
    } finally {
      if (!controller.signal.aborted) { setBusy(false); pending.current = null; }
    }
  }

  function retry() { setBusy(true); setFailed(false); setAttempt((value) => value + 1); }

  return (
    <section className="feed-content" aria-label={m.feedRegion}>
      <p className="sr-only" role="status">{busy ? (page ? m.loadingMore : m.loading) : ""}</p>
      <div className="feed-update-slot">
        {update ? <div className="feed-update"><p role="status">{m.updates}</p><button className="feed-button" disabled={busy} onClick={applyUpdate}>{m.applyUpdate}</button></div> : null}
        {refreshFailed ? <p role="status" className="feed-notice">{m.refreshFailure}</p> : null}
      </div>
      {!page && busy ? <FeedSkeleton /> : null}
      {!page && failed ? (
        <div className="feed-empty">
          <h2>{canStartLatest ? m.restoreFeedTitle : m.loadFailure}</h2>
          <p>{canStartLatest ? m.restoreFeedFailure : m.loadFailureDetail}</p>
          <div className="feed-recovery-actions">
            <button className="feed-button" onClick={retry}>{m.retry}</button>
            {canStartLatest ? <button className="feed-button" onClick={() => {
              feedNavigation.clear();
              scrollAnchor.current = { id: "feed-title", top: 0, fallbackY: 0, focus: true };
              setCanStartLatest(false);
              retry();
            }}>{m.startLatest}</button> : null}
          </div>
        </div>
      ) : null}
      {page?.items.length === 0 ? (
        <div className="feed-empty">
          <div className="empty-mark" aria-hidden="true"><span /><span /><span /></div>
          <h2>{m.emptyTitle}</h2>
          <p>{m.emptyDetail}</p>
        </div>
      ) : null}
      {page && page.items.length > 0 ? <p className="feed-notice">{m.translationNotice}</p> : null}
      {page && page.items.length > 0 ? (
        <ul className="article-list">
          {page.items.map((article) => <ArticleRow key={article.id} article={article} onOpen={() => {
            const row = document.getElementById(`article-${article.id}`);
            feedNavigation.save({ locale, minimumId: page.items.at(-1)?.id ?? null, id: row?.id ?? "", top: row?.getBoundingClientRect().top ?? 0, fallbackY: window.scrollY, focus: true });
          }} />)}
        </ul>
      ) : null}
      {page && failed ? <p role="status" className="feed-notice">{m.paginationFailure}</p> : null}
      {page?.next_before ? (
        <div className="feed-pagination"><button className="feed-button" disabled={busy} onClick={() => void loadMore()}>{busy ? m.loadingShort : failed ? m.retryMore : m.loadMore}</button></div>
      ) : null}
      <noscript><p>{m.noScript}</p></noscript>
    </section>
  );
}

export function ArticleRow({ article, topics = [], contentType, display, children, href, onOpen }: {
  article: Article;
  href?: string;
  onOpen?: () => void;
  topics?: readonly string[];
  contentType?: "news" | "paper";
  display?: { title: string; summary: string; language: string };
  children?: ReactNode;
}) {
  const { locale, messages: m } = useI18n();
  // React renders source text as text, never as publisher-supplied HTML.
  let language: string | undefined;
  let languageName: string | undefined;
  try {
    language = Intl.getCanonicalLocales(article.original_language)[0];
    languageName = new Intl.DisplayNames([locale], { type: "language" }).of(language);
  } catch { language = undefined; }
  return (
    <li className="article-row" id={`article-${article.id}`}>
      <article>
        <div className="article-meta">{contentType === "paper" ? <span>{m.paperExample}</span> : null}<span>{article.source_name}</span><ArticleDate value={article.published_at} label={m.published} />{!article.published_at ? <span>{m.missingDate}</span> : null}</div>
        <h2 lang={display?.language ?? language}><Link href={href ?? `/articles/${article.id}`} onClick={(event) => {
          if (!event.defaultPrevented && event.button === 0 && !event.metaKey && !event.ctrlKey && !event.shiftKey && !event.altKey) onOpen?.();
        }}>{display?.title ?? article.title}</Link></h2>
        {(display?.summary ?? article.summary) ? <p className="article-summary" lang={display?.language ?? language}>{display?.summary ?? article.summary}</p> : null}
        {topics.length > 0 ? <ul className="article-topics" aria-label={m.articleTopics}>{topics.map((topic) => <li key={topic}>{topic}</li>)}</ul> : null}
        <div className="article-meta">{!children ? <span>{m.originalLanguage}: {languageName ?? m.unknown}</span> : null}<ArticleDate value={article.source_updated_at} label={m.updated} /></div>
        <a className="article-source-link" href={article.original_url} target="_blank" rel="noopener noreferrer">{m.readSource}<ArrowTopRightIcon aria-hidden="true" /><span className="sr-only"> ({m.sourceNewTab})</span></a>
        {children}
      </article>
    </li>
  );
}

function FeedSkeleton() {
  return <div className="feed-skeleton" aria-hidden="true">{[0, 1, 2].map((key) => <div className="skeleton-row" key={key}><span className="skeleton-meta" /><span className="skeleton-title" /><span className="skeleton-copy" /><span className="skeleton-copy-short" /></div>)}</div>;
}
