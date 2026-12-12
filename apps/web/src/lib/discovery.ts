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
export type DiscoverySelection = { area: Area; topics: TopicID[] };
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
  return { area: selectedArea, topics: [...new Set(topics)].sort() };
}

export function discoveryHref(area: Area, topics: readonly TopicID[]): string {
  const selected = [...new Set(topics)].sort();
  if (selected.length === 1) return `/topics/${selected[0]}${area === "papers" ? "?area=papers" : ""}`;
  const query = new URLSearchParams();
  for (const topic of selected) query.append("topic", topic);
  return `${area === "papers" ? "/papers" : "/feed"}${query.size ? `?${query}` : ""}`;
}

export function articleURL(selection?: DiscoverySelection, cursor?: string | null): string {
  const query = new URLSearchParams();
  if (selection) {
    query.set("area", selection.area);
    for (const topic of selection.topics) query.append("topic", topic);
  }
  if (cursor) query.set(selection ? "cursor" : "before", cursor);
  return `/api/articles${query.size ? `?${query}` : ""}`;
}
