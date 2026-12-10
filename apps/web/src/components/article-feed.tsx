"use client";

import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { ArrowTopRightIcon } from "@radix-ui/react-icons";
import { parseArticlePage, type Article, type ArticlePage } from "@/lib/article-contract";
import { fetchArticleWindow, sameArticles } from "@/lib/feed-refresh";

function ArticleDate({ value, label }: { value: string | null; label: string }) {
  if (!value) return null;
  return <span>{label} <time dateTime={value}>{new Intl.DateTimeFormat("pt-BR", { dateStyle: "medium", timeZone: "UTC" }).format(new Date(value))}</time></span>;
}

export function ArticleFeed() {
  const [page, setPage] = useState<ArticlePage | null>(null);
  const [busy, setBusy] = useState(true);
  const [failed, setFailed] = useState(false);
  const [attempt, setAttempt] = useState(0);
  const [update, setUpdate] = useState<ArticlePage | null>(null);
  const [refreshFailed, setRefreshFailed] = useState(false);
  const pending = useRef<AbortController | null>(null);
  const scrollAnchor = useRef<{ id: string; top: number; fallbackY: number; focus: boolean } | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    pending.current = controller;
    async function load() {
      try {
        const response = await fetch("/api/articles", { cache: "no-store", signal: AbortSignal.any([controller.signal, AbortSignal.timeout(8000)]) });
        if (!response.ok) throw new Error("Articles unavailable");
        const result = parseArticlePage(await response.json());
        if (!controller.signal.aborted) { setPage(result); setFailed(false); }
      } catch {
        if (!controller.signal.aborted) setFailed(true);
      } finally {
        if (!controller.signal.aborted) { setBusy(false); pending.current = null; }
      }
    }
    void load();
    return () => { controller.abort(); pending.current?.abort(); };
  }, [attempt]);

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
    <section className="feed-content" aria-label="Feed de notícias">
      <p className="sr-only" role="status">{busy ? (page ? "Carregando mais publicações." : "Carregando publicações.") : ""}</p>
      <div className="feed-update-slot">
        {update ? <div className="feed-update"><p role="status">Há novidades no feed.</p><button className="feed-button" disabled={busy} onClick={applyUpdate}>Aplicar atualização</button></div> : null}
        {refreshFailed ? <p role="status" className="feed-notice">Não foi possível verificar atualizações. O conteúdo carregado foi mantido; tentaremos novamente automaticamente.</p> : null}
      </div>
      {!page && busy ? <FeedSkeleton /> : null}
      {!page && failed ? (
        <div className="feed-empty">
          <h2>Não foi possível carregar as publicações.</h2>
          <p>O feed está indisponível no momento. Tente novamente em instantes.</p>
          <button className="feed-button" onClick={retry}>Tentar novamente</button>
        </div>
      ) : null}
      {page?.items.length === 0 ? (
        <div className="feed-empty">
          <div className="empty-mark" aria-hidden="true"><span /><span /><span /></div>
          <h2>As primeiras leituras<br />estão a caminho.</h2>
          <p>Ainda não há notícias publicadas. Quando estiverem disponíveis, você encontrará aqui os títulos, as fontes e os links originais.</p>
        </div>
      ) : null}
      {page && page.items.length > 0 ? (
        <ul className="article-list">
          {page.items.map((article) => <ArticleRow key={article.id} article={article} />)}
        </ul>
      ) : null}
      {page && failed ? <p role="status" className="feed-notice">Não foi possível carregar mais publicações. As notícias já carregadas continuam disponíveis. Tente novamente pelo botão abaixo.</p> : null}
      {page?.next_before ? (
        <div className="feed-pagination"><button className="feed-button" disabled={busy} onClick={() => void loadMore()}>{busy ? "Carregando…" : failed ? "Tentar carregar mais" : "Carregar mais publicações"}</button></div>
      ) : null}
      <noscript><p>Ative o JavaScript para carregar as publicações e navegar pelo feed.</p></noscript>
    </section>
  );
}

export function ArticleRow({ article, topics = [], contentType }: { article: Article; topics?: readonly string[]; contentType?: "news" | "paper" }) {
  // React renders source text as text, never as publisher-supplied HTML.
  let language: string | undefined;
  let languageName: string | undefined;
  try {
    language = Intl.getCanonicalLocales(article.original_language)[0];
    languageName = new Intl.DisplayNames(["pt-BR"], { type: "language" }).of(language);
  } catch { language = undefined; }
  return (
    <li className="article-row" id={`article-${article.id}`}>
      <article>
        <div className="article-meta">{contentType === "paper" ? <span>Paper · exemplo fictício</span> : null}<span>{article.source_name}</span><ArticleDate value={article.published_at} label="Publicado em" />{!article.published_at ? <span>Data de publicação não informada</span> : null}</div>
        <h2 lang={language}><a href={article.original_url} target="_blank" rel="noopener noreferrer">{article.title}<ArrowTopRightIcon aria-hidden="true" /><span className="sr-only"> (abre a fonte em nova aba)</span></a></h2>
        {article.summary ? <p className="article-summary" lang={language}>{article.summary}</p> : null}
        {topics.length > 0 ? <ul className="article-topics" aria-label="Tópicos da publicação">{topics.map((topic) => <li key={topic}>{topic}</li>)}</ul> : null}
        <div className="article-meta"><span>Idioma original: {languageName ?? "não informado"}</span><ArticleDate value={article.source_updated_at} label="Atualizado na fonte em" /></div>
      </article>
    </li>
  );
}

function FeedSkeleton() {
  return <div className="feed-skeleton" aria-hidden="true">{[0, 1, 2].map((key) => <div className="skeleton-row" key={key}><span className="skeleton-meta" /><span className="skeleton-title" /><span className="skeleton-copy" /><span className="skeleton-copy-short" /></div>)}</div>;
}
