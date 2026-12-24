"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { parseArticlePage, type Article } from "@/lib/article-contract";
import { articleURL, type DiscoverySelection } from "@/lib/discovery";
import { useI18n } from "./i18n-provider";

/** Shown related publications; one more is fetched in case the reading itself is among the newest. */
const shown = 3;

/**
 * Up to three recent publications sharing the reading's area and topics
 * (issue #215), from the same localized feed Go filters and groups. A failed
 * or empty lookup shows nothing: the reading is complete without it.
 */
export function RelatedStories({ id, selection }: { id: number; selection: DiscoverySelection }) {
  const { locale, messages: m } = useI18n();
  const [items, setItems] = useState<Article[] | null>(null);
  const query = articleURL(selection);
  useEffect(() => {
    const controller = new AbortController();
    (async () => {
      try {
        const response = await fetch(`${query}&limit=${shown + 1}`, { cache: "no-store", signal: AbortSignal.any([controller.signal, AbortSignal.timeout(8000)]) });
        if (!response.ok) throw new Error("Related unavailable");
        const page = parseArticlePage(await response.json(), true, locale);
        if (!controller.signal.aborted) setItems(page.items.filter((item) => item.id !== id).slice(0, shown));
      } catch {
        if (!controller.signal.aborted) setItems([]);
      }
    })();
    return () => controller.abort();
  }, [id, query, locale]);
  if (items?.length === 0) return null;
  return <section className="related-stories" aria-labelledby="related-stories-title" aria-busy={items === null}>
    <h2 id="related-stories-title">{m.relatedStories}</h2>
    {items === null ? <ul aria-hidden="true">{Array.from({ length: shown }, (_, index) => <li key={index} className="related-skeleton"><span /><span /></li>)}</ul>
      : <ul>{items.map((item) => {
        const translated = item.reading?.status === "translated" ? item.reading : null;
        return <li key={item.id}>
          <Link href={`/articles/${item.id}`} lang={translated ? translated.display_language : item.original_language || undefined}>{translated ? translated.content.title : item.title}</Link>
          <span>{item.source_name}</span>
        </li>;
      })}</ul>}
  </section>;
}
