import type { Article } from "./article-contract.ts";
import type { Locale } from "./i18n/locales.ts";

export type PreviewChoice = "platform" | "original" | Locale;
export type PreviewText = { title: string; summary: string };
export type PreviewArticle = Article & {
  original_language: Locale;
  previewTopics: string[];
  previewContentType: "news" | "paper";
  previewVariants: Record<Locale, PreviewText>;
};

// Selects authored development fixtures only. Production admission, version
// matching and translation policy remain in Go's readinglanguage module.
export function selectPreviewText(article: PreviewArticle, platform: Locale, choice: PreviewChoice) {
  const language = choice === "original" ? article.original_language : choice === "platform" ? platform : choice;
  return { ...article.previewVariants[language], language, demonstrationTranslation: language !== article.original_language };
}

// Isolated display filters for authored fixtures, never production taxonomy.
export type PreviewContentType = "all" | "news" | "paper";
export function filterPreviewArticles(items: PreviewArticle[], topic: string, contentType: PreviewContentType) {
  return items.filter((item) => (!topic || item.previewTopics.includes(topic)) && (contentType === "all" || item.previewContentType === contentType));
}
