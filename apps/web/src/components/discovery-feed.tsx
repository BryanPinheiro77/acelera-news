"use client";

import Link from "next/link";
import { useMemo, useOptimistic, useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { ArticleFeed } from "./article-feed";
import { BackToTop } from "./back-to-top";
import { DiscoveryNav } from "./discovery-nav";
import { SiteHeader } from "./site-header";
import { useI18n } from "./i18n-provider";
import { discoveryHref, isTopic, topicCatalog, type DiscoverySelection, type Area } from "@/lib/discovery";
import styles from "./discovery-nav.module.css";

export function DiscoveryFeed({ value, area }: { value: DiscoverySelection | null; area: Area }) {
  const { locale, messages: m } = useI18n();
  const router = useRouter();
  const [pending,startTransition] = useTransition();
  const selectedArea = value?.area ?? area;
  const topicsKey = value?.topics.join(",") ?? "";
  const search = value?.query ?? "";
  const selection = useMemo(() => ({ area: selectedArea, topics: topicsKey ? topicsKey.split(",").filter(isTopic) : [], ...(search ? { query: search } : {}) }),[selectedArea,topicsKey,search]);
  const [navigation,setNavigation] = useOptimistic(selection);
  const [draft,setDraft] = useState(search);
  const key = `${locale}:${selectedArea}:${topicsKey}:${search}`;
  const topic = selection.topics.length === 1 ? topicCatalog.find((topic) => topic.id === selection.topics[0]) : null;
  const areaName = selectedArea === "papers" ? m.papers : m.news;
  return <>
    <SiteHeader active="feed" className={styles.header}>
      <DiscoveryNav area={navigation.area} topics={navigation.topics} onSelect={(area,topics) => {
        startTransition(() => { setNavigation({area,topics});router.push(discoveryHref(area,topics,search)); });
      }} />
    </SiteHeader>
    <main id="main-content" className="feed-main" aria-busy={pending}>
      <div className="feed-heading">
        <h1 id="feed-title" tabIndex={-1}>{search ? <>{m.searchResultsFor} <span>“{search}”</span></> : topic ? `${m[topic.message]} · ${areaName}` : areaName}</h1>
        <p>{m.feedDescription}</p>
      </div>
      <form className="feed-search" role="search" onSubmit={(event) => {
        event.preventDefault();
        const next = draft.trim();
        startTransition(() => router.push(discoveryHref(selection.area, selection.topics, next || undefined)));
      }}>
        <label className="sr-only" htmlFor="feed-search-input">{m.searchLabel}</label>
        <input id="feed-search-input" type="search" name="q" value={draft} maxLength={100} placeholder={m.searchPlaceholder}
          onChange={(event) => setDraft(event.target.value)} autoComplete="off" enterKeyHint="search" />
        <button type="submit" className="feed-button">{m.searchSubmit}</button>
        {search ? <Link className="text-link" href={discoveryHref(selection.area, selection.topics)} onClick={() => setDraft("")}>{m.clearSearch}</Link> : null}
      </form>
      <p className="sr-only" role="status">{pending ? m.changingFilters : ""}</p>
      {value ? <ArticleFeed key={key} selection={selection} /> : <div className="feed-empty" role="alert">
        <h2>{m.invalidFilters}</h2><p>{m.invalidFiltersDetail}</p><Link href={area === "papers" ? "/papers" : "/feed"}>{m.clearFilters}</Link>
      </div>}
      <BackToTop target="feed-title" />
    </main>
  </>;
}
