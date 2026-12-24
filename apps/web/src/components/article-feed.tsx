"use client";

import { plainMath } from "@/lib/tex";
import Link from "next/link";
import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { useI18n } from "./i18n-provider";
import { AlsoInSources } from "./also-in";
import { languageName } from "@/lib/i18n/language-names";
import { ArrowTopRightIcon } from "@radix-ui/react-icons";
import { compareFeed, parseArticlePage, type Article, type ArticlePage, type ContentType, type FeedPosition } from "@/lib/article-contract";
import { articleURL, discoveryHref, topicCatalog, type DiscoverySelection, type Area } from "@/lib/discovery";
import { fetchArticleWindow, sameArticles } from "@/lib/feed-refresh";
import { useReadingPreferences } from "./reading-preferences";
import { markUnsafeToReload } from "@/lib/release-watch";

// Real feed rows render only in the browser, after the API request, so a time
// can use the reader's own time zone without a hydration mismatch; synthetic
// demonstration rows are prerendered and keep the date only. Catalog and
// arXiv days, and source dates given without a time (stored at 00:00 UTC),
// stay calendar dates: converting them would show the previous day west of UTC.
function ArticleDate({ value, label, withTime = false }: { value: string | null; label: string; withTime?: boolean }) {
  const { locale } = useI18n();
  if (!value) return null;
  const date = new Date(value);
  const dateOnly = !withTime || date.getTime() % 86_400_000 === 0;
  const format: Intl.DateTimeFormatOptions = dateOnly ? { dateStyle: "medium", timeZone: "UTC" } : { dateStyle: "medium", timeStyle: "short" };
  return <span>{label} <time dateTime={value}>{new Intl.DateTimeFormat(locale, format).format(date)}</time></span>;
}

function positionOf({ id, feed_at }: FeedPosition): FeedPosition { return feed_at ? { id, feed_at } : { id }; }
function boundaryOf(article: Article) { return { ...positionOf(article), cursor: article.cursor_after }; }

export function ArticleFeed({ selection }: { selection?: DiscoverySelection }) {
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
  const loadedBoundary = useRef<(FeedPosition & { cursor?: string }) | null>(null);
  const scrollAnchor = useRef<{ id: string; top: number; fallbackY: number; focus: boolean } | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    pending.current = controller;
    async function load() {
      const saved = feedNavigation.read(locale, selection);
      try {
        // Saved geometry never bypasses fresh Go publication/admission checks.
        const result = await fetchArticleWindow(saved?.boundary ?? null, AbortSignal.any([controller.signal, AbortSignal.timeout(8000)]), selection, saved?.cursor, locale);
        if (!controller.signal.aborted) {
          const last = result.items.at(-1);
          loadedBoundary.current = saved?.boundary ? { ...saved.boundary, cursor: saved.cursor } : last ? boundaryOf(last) : null;
          if (saved) { scrollAnchor.current = saved; feedNavigation.clear(); }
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
  }, [attempt, locale, selection, feedNavigation]);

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
        const boundary = loadedBoundary.current;
        const result = await fetchArticleWindow(boundary ? positionOf(boundary) : null, AbortSignal.any([active.signal, AbortSignal.timeout(8000)]), selection, boundary?.cursor, locale);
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
  }, [page, selection, locale]);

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
    if (!loadedBoundary.current) {
      const last = update.items.at(-1);
      if (last) loadedBoundary.current = boundaryOf(last);
    }
    setPage(update);
    setUpdate(null);
    setFailed(false);
  }

  async function loadMore() {
    const cursor = selection ? page?.next_cursor : page?.next_before;
    if (!page || !cursor || busy) return;
    pending.current?.abort();
    const controller = new AbortController();
    pending.current = controller;
    setBusy(true);
    setFailed(false);
    setUpdate(null);
    try {
      const response = await fetch(articleURL(selection,cursor), {
        cache: "no-store", signal: AbortSignal.any([controller.signal, AbortSignal.timeout(8000)]),
      });
      if (!response.ok) throw new Error("Articles unavailable");
      const result = parseArticlePage(await response.json(), Boolean(selection), locale);
      if (result.reading_language !== page.reading_language) throw new Error("Feed locale changed");
      markUnsafeToReload(); // Older pages cannot be rebuilt by a reload (ADR 0046).
      const boundary = page.items.at(-1);
      if (boundary && result.items[0] && compareFeed(boundary, result.items[0]) >= 0) throw new Error("Invalid continuation order");
      if (!controller.signal.aborted) {
        const last = result.items.at(-1);
        if (last) loadedBoundary.current = boundaryOf(last);
      }
      if (!controller.signal.aborted) setPage((current) => {
        const existing = new Set(current?.items.map((item) => item.id));
        return { ...result, items: [...(current?.items ?? []), ...result.items.filter((item) => !existing.has(item.id))] };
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
          <h2>{selection?.query ? m.searchEmptyTitle : selection ? m.discoveryEmptyTitle : m.emptyTitle}</h2>
          <p>{selection?.query ? m.searchEmptyDetail : selection ? m.discoveryEmptyDetail : m.emptyDetail}</p>
        </div>
      ) : null}
      {page && page.items.length > 0 ? (
        <ul className="article-list">
          {page.items.map((article) => <ArticleRow key={article.id} article={article} area={selection?.area} onOpen={() => {
            const row = document.getElementById(`article-${article.id}`);
            const boundary = loadedBoundary.current;
            feedNavigation.save({ locale, selection, articleId: article.id, boundary: boundary ? positionOf(boundary) : null, cursor: boundary?.cursor, id: row?.id ?? "", top: row?.getBoundingClientRect().top ?? 0, fallbackY: window.scrollY, focus: true });
          }} />)}
        </ul>
      ) : null}
      {page && failed ? <p role="status" className="feed-notice">{m.paginationFailure}</p> : null}
      {(selection ? page?.next_cursor : page?.next_before) ? (
        <div className="feed-pagination"><button className="feed-button" disabled={busy} onClick={() => void loadMore()}>{busy ? m.loadingShort : failed ? m.retryMore : m.loadMore}</button></div>
      ) : null}
      <noscript><p>{m.noScript}</p></noscript>
    </section>
  );
}

export function ArticleRow({ article, topics, contentType = article.content_type, area = "news", demonstration = false, display, children, href, onOpen, headingLevel = 2, revealOnScroll = false }: {
  article: Article;
  headingLevel?: 2 | 3;
  revealOnScroll?: boolean;
  href?: string;
  onOpen?: () => void;
  topics?: readonly string[];
  contentType?: ContentType;
  area?: Area;
  demonstration?: boolean;
  display?: { title: string; summary: string; language: string };
  children?: ReactNode;
}) {
  const { locale, messages: m } = useI18n();
  // React renders source text as text, never as publisher-supplied HTML.
  let language: string | undefined;
  try {
    language = Intl.getCanonicalLocales(article.original_language)[0];
  } catch { language = undefined; }
  const originalName = language ? languageName(locale, language) : undefined;
  const Heading = headingLevel === 3 ? "h3" : "h2";
  const reading = article.reading;
  const shown = display ?? (reading?.status === "translated" ? { ...reading.content, language: reading.display_language } : undefined);
  const translationStates = {
    queued: m.feedTranslationQueued,
    pending: m.feedTranslationPending,
    failed: m.feedTranslationFailed,
    unavailable: m.feedTranslationUnavailable,
    original: null,
  };
  const translation = reading?.status === "translated"
    ? reading.translation_kind === "human" ? m.humanTranslation : m.machineTranslation
    : reading ? translationStates[reading.status] : null;
  return (
    <li data-landing-reveal={revealOnScroll ? "" : undefined} className="article-row" id={`article-${article.id}`}>
      <article>
        <div className="article-meta">{contentType === "paper" ? <span>{demonstration ? m.paperExample : m.papers}</span> : contentType === "security-advisory" ? <span>{m.securityAdvisory}</span> : null}<span className="article-source-name">{article.source_name}</span><ArticleDate value={article.published_at} label={m.published} withTime={!demonstration} />{!article.published_at ? article.catalog_added_at ? <ArticleDate value={article.catalog_added_at} label={m.catalogAdded} /> : article.announced_at ? <ArticleDate value={article.announced_at} label={m.announcedOnArxiv} /> : <span>{m.missingDate}</span> : null}</div>
        <Heading lang={shown?.language ?? language}><Link href={href ?? `/articles/${article.id}`} onClick={(event) => {
          if (!event.defaultPrevented && event.button === 0 && !event.metaKey && !event.ctrlKey && !event.shiftKey && !event.altKey) onOpen?.();
        }}>{plainMath(shown?.title ?? article.title)}</Link></Heading>
        {(shown?.summary ?? article.summary) ? <p className="article-summary" lang={shown?.language ?? language}>{plainMath(shown?.summary ?? article.summary)}</p> : null}
        {article.partial_summary ? <p className="article-partial-note">{m.partialSummary}</p> : null}
        {topics && topics.length > 0 ? <ul className="article-topics" aria-label={m.articleTopics}>{topics.map((topic) => <li key={topic}>{topic}</li>)}</ul> : null}
        {!topics && (article.topics?.length ?? 0) > 0 ? <ul className="article-topics" aria-label={m.articleTopics}>{article.topics!.map((id) => <li key={id}><Link href={discoveryHref(area,[id])}>{m[topicCatalog.find((topic) => topic.id === id)!.message]}</Link></li>)}</ul> : null}
        <div className="article-meta">{!children ? <span>{m.originalLanguage}: {originalName ?? m.unknown}</span> : null}{translation ? <span>{translation}</span> : null}{contentType === "paper" && !demonstration ? <span>{article.peer_reviewed ? m.peerReviewed : m.peerReviewUnknown}</span> : null}{article.confirmation ? <span>{article.confirmation === "confirmed" ? m.newsConfirmed : `${article.confirmation === "official" ? m.newsOfficial : m.newsReportedBy} ${article.source_name}`}</span> : null}<ArticleDate value={article.source_updated_at} label={m.updated} withTime={!demonstration} /></div>
        <AlsoInSources reports={article.also_in} />
        <a className="article-source-link" href={article.original_url} target="_blank" rel="noopener noreferrer">{m.readSource}<ArrowTopRightIcon aria-hidden="true" /><span className="sr-only"> ({m.sourceNewTab})</span></a>
        {children}
      </article>
    </li>
  );
}

export function FeedSkeleton({ variant = "default" }: { variant?: "default" | "editorial" }) {
  if (variant === "editorial") return <div className="feed-skeleton editorial-skeleton" aria-hidden="true">{[0, 1, 2].map((key) => <div data-landing-reveal className="skeleton-row" key={key}>
    <div className="skeleton-masthead"><span className="skeleton-meta" /><span className="skeleton-date" /></div>
    <div className="skeleton-headline"><span /><span /><span /></div>
    <div className="skeleton-summary"><span /><span /><span /></div>
    <span className="skeleton-topic" /><span className="skeleton-language" /><span className="skeleton-link" />
  </div>)}</div>;
  return <div className="feed-skeleton" aria-hidden="true">{[0, 1, 2].map((key) => <div className="skeleton-row" key={key}><span className="skeleton-meta" /><span className="skeleton-title" /><span className="skeleton-copy" /><span className="skeleton-copy-short" /></div>)}</div>;
}
