"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { useI18n } from "./i18n-provider";
import { ArticleRow, FeedSkeleton } from "./article-feed";
import { Arrow } from "./arrow";
import type { Article } from "@/lib/article-contract";
import { fetchLandingNews } from "@/lib/landing-news";

type NewsState = { status: "loading" } | { status: "failed" } | { status: "ready"; items: Article[] };
const skeletonDelayMs = 300;

export function LandingRecentNews() {
  const { locale } = useI18n();
  return <RecentNewsRequest key={locale} />;
}

function RecentNewsRequest() {
  const { locale, messages: m } = useI18n();
  const [state, setState] = useState<NewsState>({ status: "loading" });
  const [showLoading, setShowLoading] = useState(false);
  const [attempt, setAttempt] = useState(0);
  const heading = useRef<HTMLHeadingElement>(null);
  const retried = useRef(false);

  useEffect(() => {
    const controller = new AbortController();
    let pending = true;
    const timer = window.setTimeout(() => { if (pending) setShowLoading(true); }, skeletonDelayMs);
    async function load() {
      try {
        const items = await fetchLandingNews(locale, controller.signal);
        if (!controller.signal.aborted) setState({ status: "ready", items });
      } catch {
        if (!controller.signal.aborted) setState({ status: "failed" });
      } finally {
        pending = false;
        window.clearTimeout(timer);
      }
    }
    void load();
    return () => { pending = false; window.clearTimeout(timer); controller.abort(); };
  }, [locale, attempt]);

  useEffect(() => {
    function restored(event: PageTransitionEvent) {
      if (!event.persisted) return;
      setShowLoading(false);
      setState({ status: "loading" });
      setAttempt((value) => value + 1);
    }
    window.addEventListener("pageshow", restored);
    return () => window.removeEventListener("pageshow", restored);
  }, []);

  useEffect(() => {
    if (state.status !== "loading" && retried.current) {
      const destination = heading.current ?? document.getElementById("reading-title");
      destination?.focus({ preventScroll: true });
      retried.current = false;
    }
  }, [state]);

  if (state.status === "ready" && state.items.length === 0 || state.status === "loading" && !showLoading) return null;
  return <section data-landing-watch id="latest-news" className="landing-recent" aria-labelledby="latest-news-title" aria-busy={state.status === "loading"}>
    <div data-landing-reveal className="landing-recent-header">
      <h2 id="latest-news-title" ref={heading} tabIndex={-1}>{m.landingRecentNews}</h2>
      <Link href="/feed" className="text-link accent-link">{m.landingViewAll} <Arrow /></Link>
    </div>
    {state.status === "loading" ? <div data-landing-reveal role="status"><span className="sr-only">{m.loading}</span><FeedSkeleton variant="editorial" /></div>
      : state.status === "failed" ? <div className="feed-empty" role="status">
        <p>{m.landingNewsFailure}</p>
        <button className="feed-button" onClick={() => { retried.current = true; setShowLoading(true); setState({ status: "loading" }); setAttempt((value) => value + 1); }}>{m.retry}</button>
      </div>
        : <ul data-landing-reveal className="article-list">{state.items.map((article) => <ArticleRow key={article.id} article={article} headingLevel={3} />)}</ul>}
  </section>;
}
