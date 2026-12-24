export const topicCatalog = [
  { id: "ai", message: "topicAI" },
  { id: "security", message: "topicSecurity" },
  { id: "development", message: "topicDevelopment" },
  { id: "science", message: "topicScience" },
  { id: "open-source", message: "topicOpenSource" },
  { id: "web", message: "topicWeb" },
] as const;
export type TopicID = typeof topicCatalog[number]["id"];
export type Area = "news" | "papers";
export type DiscoverySelection = { area: Area; topics: TopicID[]; query?: string };

// Reader search text (issue #110). Go folds and validates the words.
export const MAX_SEARCH_LENGTH = 100;
export function searchQuery(value: string | string[] | undefined): string | null | undefined {
  if (value === undefined) return undefined;
  if (typeof value !== "string") return null;
  const query = value.trim().replace(/\s+/g, " ");
  if (query === "") return undefined;
  return Array.from(query).length > MAX_SEARCH_LENGTH ? null : query;
}
export type SearchValues = Record<string, string | string[] | undefined>;

export function isTopic(value: string): value is TopicID {
  return topicCatalog.some((topic) => topic.id === value);
}

// URL/transport normalization only. Go validates the authoritative filter policy.
export function routeSelection(area: Area, values: SearchValues, topic?: TopicID): DiscoverySelection | null {
  if (!topic && values.area !== undefined) return null;
  const raw = values.topic === undefined ? [] : typeof values.topic === "string" ? [values.topic] : values.topic;
  const topics = topic ? [topic, ...raw] : raw;
  const selectedArea = values.area ?? area;
  if ((selectedArea !== "news" && selectedArea !== "papers") || topics.length > topicCatalog.length || !topics.every(isTopic)) return null;
  const query = searchQuery(values.q);
  if (query === null) return null;
  return { area: selectedArea, topics: [...new Set(topics)].sort(), ...(query ? { query } : {}) };
}

export function discoveryHref(area: Area, topics: readonly TopicID[], search?: string): string {
  const selected = [...new Set(topics)].sort();
  const query = new URLSearchParams();
  if (selected.length === 1) {
    if (area === "papers") query.set("area", "papers");
    if (search) query.set("q", search);
    return `/topics/${selected[0]}${query.size ? `?${query}` : ""}`;
  }
  for (const topic of selected) query.append("topic", topic);
  if (search) query.set("q", search);
  return `${area === "papers" ? "/papers" : "/feed"}${query.size ? `?${query}` : ""}`;
}

export function articleURL(selection?: DiscoverySelection, cursor?: string | null): string {
  const query = new URLSearchParams();
  if (selection) {
    query.set("area", selection.area);
    for (const topic of selection.topics) query.append("topic", topic);
    if (selection.query) query.set("q", selection.query);
    query.set("order", "date"); // ADR 0063; Go keeps ID order for clients that omit it.
  }
  if (cursor) query.set(selection ? "cursor" : "before", cursor);
  return `/api/articles${query.size ? `?${query}` : ""}`;
}
