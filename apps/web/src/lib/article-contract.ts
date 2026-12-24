import { isCalendarDay, isConfirmation, parseAlsoIn, type AlsoIn, type Confirmation } from "./reading-contract.ts";
import { isTopic, type TopicID } from "./discovery.ts";
import { isLocale, type Locale } from "./i18n/locales.ts";

export type ContentType = "unknown" | "news" | "paper" | "security-advisory";
type FeedReading =
  | { status: "translated"; display_language: Locale; translation_kind: "machine" | "human"; content: { title: string; summary: string } }
  | { status: "original" | "queued" | "pending" | "failed" | "unavailable"; display_language: string };

export type Article = {
  id: number;
  title: string;
  summary: string;
  original_url: string;
  original_language: string;
  source_name: string;
  published_at: string | null;
  source_updated_at: string | null;
  content_type?: ContentType;
  topics?: TopicID[];
  cursor_after?: string;
  reading?: FeedReading;
  partial_summary?: boolean;
  peer_reviewed?: boolean;
  confirmation?: Confirmation;
  catalog_added_at?: string;
  /** When arXiv announced a paper; not a publication date. */
  announced_at?: string;
  /** The date the feed orders by (ADR 0063); absent from older API responses. */
  feed_at?: string;
  /** Other sources' reports grouped under this story (ADR 0067). */
  also_in?: AlsoIn[];
};

export type FeedPosition = { id: number; feed_at?: string };

/**
 * Negative when `a` is listed before `b`. Date-ordered responses (ADR 0063)
 * carry `feed_at`, newest first with ID tie-breaks; ID-ordered ones do not.
 * Positions from different orders are never compared.
 */
export function compareFeed(a: FeedPosition, b: FeedPosition): number {
  if ((a.feed_at === undefined) !== (b.feed_at === undefined)) throw new Error("Feed order changed");
  const byDate = a.feed_at && b.feed_at ? Date.parse(b.feed_at) - Date.parse(a.feed_at) : 0;
  return byDate || b.id - a.id;
}

export type ArticlePage = { items: Article[]; next_before: string | null; next_cursor?: string | null; reading_language?: Locale };

function cursor(value: unknown): value is string { return typeof value === "string" && /^[A-Za-z0-9_-]{1,256}$/.test(value); }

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

function parseFeedReading(value: unknown, locale: Locale): FeedReading {
  if (!value || typeof value !== "object") throw new Error("Invalid feed reading");
  const { status, display_language, translation_kind, content } = value as Record<string, unknown>;
  if (status === "translated") {
    if (display_language !== locale || (translation_kind !== "machine" && translation_kind !== "human") ||
        !content || typeof content !== "object") throw new Error("Invalid feed translation");
    const body = content as Record<string, unknown>;
    const title = text(body.title);
    const summary = text(body.summary);
    if (!title.trim() || Array.from(title).length > 500 || Array.from(summary).length > 1300) throw new Error("Invalid feed translation"); // Translations run longer than originals.
    return { status, display_language: locale, translation_kind, content: { title, summary } };
  }
  if ((status !== "original" && status !== "queued" && status !== "pending" && status !== "failed" && status !== "unavailable") ||
      translation_kind !== undefined || content !== undefined ||
      typeof display_language !== "string" || !/^[a-z0-9-]{1,63}$/i.test(display_language)) throw new Error("Invalid feed reading");
  return { status, display_language };
}

// This checks the transport shape, never source admission or factual accuracy.
export function parseArticlePage(value: unknown, discovery = false, expectedLocale?: Locale): ArticlePage {
  if (!value || typeof value !== "object") throw new Error("Invalid article page");
  const page = value as Record<string, unknown>;
  const locale = page.reading_language;
  if ((locale !== undefined && !isLocale(locale)) || (expectedLocale && locale !== expectedLocale)) {
    throw new Error("Invalid feed locale");
  }
  if (!Array.isArray(page.items) || page.items.length > 50) throw new Error("Invalid article page");
  if ((discovery || page.next_cursor !== undefined) && page.next_cursor !== null && !cursor(page.next_cursor)) throw new Error("Invalid discovery cursor");
  if (page.next_before !== null && (typeof page.next_before !== "string" || !/^[1-9]\d{0,18}$/.test(page.next_before))) {
    throw new Error("Invalid article cursor");
  }
  const ids = new Set<number>();
  let previous: FeedPosition | null = null;
  const items = page.items.map((value: unknown): Article => {
    if (!value || typeof value !== "object") throw new Error("Invalid article");
    const item = value as Record<string, unknown>;
    const extra: Pick<Article,"content_type"|"topics"|"cursor_after"> = {};
    if (discovery || item.content_type !== undefined) {
      if (item.content_type !== "unknown" && item.content_type !== "news" && item.content_type !== "paper" && item.content_type !== "security-advisory") throw new Error("Invalid content type");
      extra.content_type = item.content_type;
      const topics = item.topics ?? [];
      if (!Array.isArray(topics) || topics.length > 6 || !topics.every((topic): topic is TopicID => typeof topic === "string" && isTopic(topic)) || new Set(topics).size !== topics.length) throw new Error("Invalid article topics");
      extra.topics = topics;
    }
    if (discovery || item.cursor_after !== undefined) {
      if (!cursor(item.cursor_after)) throw new Error("Invalid article cursor");
      extra.cursor_after = item.cursor_after;
    }
    if (typeof item.id !== "number" || !Number.isSafeInteger(item.id) || item.id < 1 || ids.has(item.id)) {
      throw new Error("Invalid article identity");
    }
    ids.add(item.id);
    const feedAt = item.feed_at === undefined ? undefined : date(item.feed_at);
    const position: FeedPosition = feedAt ? { id: item.id, feed_at: feedAt } : { id: item.id };
    if (previous && compareFeed(previous, position) >= 0) throw new Error("Invalid article order");
    previous = position;
    const alsoIn = parseAlsoIn(item.also_in);
    const original = new URL(text(item.original_url));
    if (!["https:", "http:"].includes(original.protocol) || original.username || original.password) {
      throw new Error("Invalid article link");
    }
    return {
      ...extra,
      ...(locale ? { reading: parseFeedReading(item.reading, locale) } : {}),
      id: item.id,
      title: text(item.title),
      summary: text(item.summary),
      original_url: original.href,
      original_language: text(item.original_language),
      source_name: text(item.source_name),
      published_at: date(item.published_at),
      source_updated_at: date(item.source_updated_at),
      ...(item.partial_summary === true ? { partial_summary: true } : {}),
      ...(item.peer_reviewed === true ? { peer_reviewed: true } : {}),
      ...(isConfirmation(item.confirmation) ? { confirmation: item.confirmation } : {}),
      ...(isCalendarDay(item.catalog_added_at) ? { catalog_added_at: item.catalog_added_at } : {}),
      ...(typeof item.announced_at === "string" && Number.isFinite(Date.parse(item.announced_at)) ? { announced_at: item.announced_at } : {}),
      ...(feedAt ? { feed_at: feedAt } : {}),
      ...(alsoIn ? { also_in: alsoIn } : {}),
    };
  });
  if (discovery && page.next_cursor !== null && (items.length === 0 || page.next_cursor !== items.at(-1)?.cursor_after)) throw new Error("Invalid continuation boundary");
  return { items, next_before: page.next_before as string | null,
    ...(page.next_cursor !== undefined ? { next_cursor: page.next_cursor as string | null } : {}),
    ...(locale ? { reading_language: locale } : {}) };
}
