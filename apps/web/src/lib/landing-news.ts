import { parseArticlePage, type Article } from "./article-contract.ts";
import type { Locale } from "./i18n/locales.ts";

// One public page only: Go owns publication, News membership and feed ordering.
export async function fetchLandingNews(locale: Locale, signal: AbortSignal): Promise<Article[]> {
  const response = await fetch("/api/articles?area=news&limit=3", {
    cache: "no-store",
    signal: AbortSignal.any([signal, AbortSignal.timeout(8000)]),
  });
  if (!response.ok) throw new Error("Landing news unavailable");
  const page = parseArticlePage(await response.json(), true, locale);
  if (page.items.length > 3) throw new Error("Unexpected landing page size");
  return page.items;
}
