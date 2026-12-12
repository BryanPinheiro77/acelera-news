import type { PreviewArticle } from "./preview-reading.ts";
import { topicCatalog, type TopicID, type Area } from "./discovery.ts";

const fixtureNames: Record<TopicID,string> = { ai: "IA", security: "Segurança", development: "Desenvolvimento", science: "Ciência", "open-source": "Open source", web: "Web" };
export const previewTopics = topicCatalog.map((topic) => ({ ...topic, fixture: fixtureNames[topic.id] }));

export type PreviewTopic = TopicID;
export type PreviewArea = Area;

// Only a fictional preview selector. Real classification and query policy belong in Go.
export function matchesPreview(article: PreviewArticle, area: PreviewArea, topics: readonly PreviewTopic[]) {
  return article.previewContentType === (area === "papers" ? "paper" : "news") &&
    (topics.length === 0 || previewTopics.some((topic) => topics.includes(topic.id) && article.previewTopics.includes(topic.fixture)));
}
