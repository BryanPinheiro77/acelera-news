"use client";

import Link from "next/link";
import { useMemo, useOptimistic, useTransition } from "react";
import { useRouter } from "next/navigation";
import { ArticleFeed } from "./article-feed";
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
  const selection = useMemo(() => ({ area: selectedArea, topics: topicsKey ? topicsKey.split(",").filter(isTopic) : [] }),[selectedArea,topicsKey]);
  const [navigation,setNavigation] = useOptimistic(selection);
  const key = `${locale}:${selectedArea}:${topicsKey}`;
  const topic = selection.topics.length === 1 ? topicCatalog.find((topic) => topic.id === selection.topics[0]) : null;
  const areaName = selectedArea === "papers" ? m.papers : m.news;
  return <>
    <SiteHeader active="feed" className={styles.header}>
      <DiscoveryNav area={navigation.area} topics={navigation.topics} onSelect={(area,topics) => {
        startTransition(() => { setNavigation({area,topics});router.push(discoveryHref(area,topics)); });
      }} />
    </SiteHeader>
    <main id="main-content" className="feed-main" aria-busy={pending}>
      <div className="feed-heading">
        <h1 id="feed-title" tabIndex={-1}>{topic ? `${m[topic.message]} · ${areaName}` : areaName}</h1>
        <p>{m.feedDescription}</p>
      </div>
      <p className="sr-only" role="status">{pending ? m.changingFilters : ""}</p>
      {value ? <ArticleFeed key={key} selection={selection} /> : <div className="feed-empty" role="alert">
        <h2>{m.invalidFilters}</h2><p>{m.invalidFiltersDetail}</p><Link href={area === "papers" ? "/papers" : "/feed"}>{m.clearFilters}</Link>
      </div>}
    </main>
  </>;
}
