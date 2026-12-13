import { parseArticlePage, type ArticlePage } from "./article-contract.ts";
import { articleURL, type DiscoverySelection } from "./discovery.ts";

export function sameArticles(left: ArticlePage, right: ArticlePage): boolean {
  return JSON.stringify(left) === JSON.stringify(right);
}

// Re-read the loaded ID range so removed/corrected entries are not blindly merged.
// The API has no cross-request snapshot token; this is a best-effort read window.
export async function fetchArticleWindow(minimumId: number | null, signal: AbortSignal, selection?: DiscoverySelection, boundaryCursor?: string): Promise<ArticlePage> {
  let cursor: string | null = null;
  const items: ArticlePage["items"] = [];
  for (let count = 0; count < 50; count++) {
    const response = await fetch(articleURL(selection,cursor), { cache: "no-store", signal });
    if (!response.ok) throw new Error("Articles unavailable");
    const page = parseArticlePage(await response.json(), Boolean(selection));
    const next = selection ? page.next_cursor : page.next_before;
    const previous = items.at(-1)?.id;
    if (previous !== undefined && page.items.some((item) => item.id >= previous)) throw new Error("Invalid article order");
    for (let index = 1; index < page.items.length; index++) {
      if (page.items[index].id >= page.items[index - 1].id) throw new Error("Invalid article order");
    }
    items.push(...page.items);
    if (!next || minimumId === null || (items.at(-1)?.id ?? Infinity) <= minimumId) {
      const retained = minimumId === null ? items : items.filter((item) => item.id >= minimumId);
      if (retained.length === 0 && items.length > 0 && minimumId !== null) {
        if (selection && !boundaryCursor) throw new Error("Missing loaded-window cursor");
        return selection ? { items: [], next_before: null, next_cursor: boundaryCursor } : { items: [], next_before: String(minimumId) };
      }
      // Do not expand into older pages merely to finish a refresh batch. The
      // cursor must point at the last retained row so no older item is skipped.
      if (retained.length > 0 && retained.length < items.length) {
        const last = retained.at(-1);
        if (!last || (selection && !last.cursor_after)) throw new Error("Invalid refresh boundary");
        return selection ? { items: retained, next_before: null, next_cursor: last.cursor_after } : { items: retained, next_before: String(last.id) };
      }
      return { ...page, items };
    }
    if (page.items.length === 0 || next === cursor) throw new Error("Invalid article pagination");
    cursor = next ?? null;
  }
  throw new Error("Refresh window exceeded");
}
