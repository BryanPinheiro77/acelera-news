import type { Article } from "./article-contract.ts";
import type { Locale } from "./i18n/locales.ts";
import type { ResearchReading } from "./reading-contract.ts";

export type PreviewChoice = "platform" | "original" | Locale;
export type PreviewText = { title: string; summary: string };
export type PreviewArticle = Article & {
  original_language: Locale;
  previewTopics: string[];
  previewContentType: "news" | "paper";
  previewVariants: Record<Locale, PreviewText>;
  previewResearch?: ResearchReading;
};

// Selects authored development fixtures only. Production admission, version
// matching and translation policy remain in Go's readinglanguage module.
export function selectPreviewText(article: PreviewArticle, platform: Locale, choice: PreviewChoice) {
  const language = choice === "original" ? article.original_language : choice === "platform" ? platform : choice;
  return { ...article.previewVariants[language], language, demonstrationTranslation: language !== article.original_language };
}
