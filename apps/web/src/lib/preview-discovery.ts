import type { PreviewArticle } from "./preview-reading.ts";

export const previewTopics = [
  { id: "ai", fixture: "IA", message: "topicAI" },
  { id: "security", fixture: "Segurança", message: "topicSecurity" },
  { id: "development", fixture: "Desenvolvimento", message: "topicDevelopment" },
  { id: "science", fixture: "Ciência", message: "topicScience" },
  { id: "open-source", fixture: "Open source", message: "topicOpenSource" },
  { id: "web", fixture: "Web", message: "topicWeb" },
] as const;

export type PreviewTopic = typeof previewTopics[number]["id"];
export type PreviewArea = "news" | "papers";

// Only a fictional preview selector. Real classification and query policy belong in Go.
export function matchesPreview(article: PreviewArticle, area: PreviewArea, topics: readonly PreviewTopic[]) {
  return article.previewContentType === (area === "papers" ? "paper" : "news") &&
    (topics.length === 0 || previewTopics.some((topic) => topics.includes(topic.id) && article.previewTopics.includes(topic.fixture)));
}
