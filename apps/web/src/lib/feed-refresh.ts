import { parseArticlePage, type ArticlePage } from "./article-contract.ts";

export function sameArticles(left: ArticlePage, right: ArticlePage): boolean {
  return JSON.stringify(left) === JSON.stringify(right);
}

// Re-read the loaded ID range so removed/corrected entries are not blindly merged.
// The API has no cross-request snapshot token; this is a best-effort read window.
export async function fetchArticleWindow(minimumId: number | null, signal: AbortSignal): Promise<ArticlePage> {
  let cursor: string | null = null;
  const items: ArticlePage["items"] = [];
  for (let count = 0; count < 50; count++) {
    const response = await fetch(`/api/articles${cursor ? `?before=${encodeURIComponent(cursor)}` : ""}`, { cache: "no-store", signal });
    if (!response.ok) throw new Error("Articles unavailable");
    const page = parseArticlePage(await response.json());
    const previous = items.at(-1)?.id;
    if (previous !== undefined && page.items.some((item) => item.id >= previous)) throw new Error("Invalid article order");
    for (let index = 1; index < page.items.length; index++) {
      if (page.items[index].id >= page.items[index - 1].id) throw new Error("Invalid article order");
    }
    items.push(...page.items);
    if (!page.next_before || minimumId === null || (items.at(-1)?.id ?? Infinity) <= minimumId) {
      const retained = minimumId === null ? items : items.filter((item) => item.id >= minimumId);
      // Do not expand into older pages merely to finish a refresh batch. The
      // cursor must point at the last retained row so no older item is skipped.
      if (retained.length > 0 && retained.length < items.length) {
        return { items: retained, next_before: String(retained.at(-1)!.id) };
      }
      return { items, next_before: page.next_before };
    }
    if (page.items.length === 0 || page.next_before === cursor) throw new Error("Invalid article pagination");
    cursor = page.next_before;
  }
  throw new Error("Refresh window exceeded");
}
