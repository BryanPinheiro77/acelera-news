export type Article = {
  id: number;
  title: string;
  summary: string;
  original_url: string;
  original_language: string;
  source_name: string;
  published_at: string | null;
  source_updated_at: string | null;
};

export type ArticlePage = { items: Article[]; next_before: string | null };

function text(value: unknown): string {
  if (typeof value !== "string") throw new Error("Invalid article response");
  return value;
}

function date(value: unknown): string | null {
  if (value === null) return null;
  const result = text(value);
  if (!Number.isFinite(Date.parse(result))) throw new Error("Invalid article date");
  return result;
}

// This checks the transport shape, never source admission or factual accuracy.
export function parseArticlePage(value: unknown): ArticlePage {
  if (!value || typeof value !== "object") throw new Error("Invalid article page");
  const page = value as Record<string, unknown>;
  if (!Array.isArray(page.items) || page.items.length > 50) throw new Error("Invalid article page");
  if (page.next_before !== null && (typeof page.next_before !== "string" || !/^[1-9]\d{0,18}$/.test(page.next_before))) {
    throw new Error("Invalid article cursor");
  }
  const ids = new Set<number>();
  const items = page.items.map((value: unknown): Article => {
    if (!value || typeof value !== "object") throw new Error("Invalid article");
    const item = value as Record<string, unknown>;
    if (typeof item.id !== "number" || !Number.isSafeInteger(item.id) || item.id < 1 || ids.has(item.id)) {
      throw new Error("Invalid article identity");
    }
    ids.add(item.id);
    const original = new URL(text(item.original_url));
    if (!["https:", "http:"].includes(original.protocol) || original.username || original.password) {
      throw new Error("Invalid article link");
    }
    return {
      id: item.id,
      title: text(item.title),
      summary: text(item.summary),
      original_url: original.href,
      original_language: text(item.original_language),
      source_name: text(item.source_name),
      published_at: date(item.published_at),
      source_updated_at: date(item.source_updated_at),
    };
  });
  return { items, next_before: page.next_before as string | null };
}
