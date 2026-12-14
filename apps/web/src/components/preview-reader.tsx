"use client";

import { useState } from "react";
import { ReadingView } from "./article-reader";
import { useI18n } from "./i18n-provider";
import type { ArticleChoice } from "./reading-preferences";
import { selectPreviewText, type PreviewArticle } from "@/lib/preview-reading";
import type { ReadingDocument } from "@/lib/reading-contract";

export function PreviewReader({ article }: { article: PreviewArticle }) {
  const { locale } = useI18n();
  return <PreviewReading key={locale} article={article} />;
}

function PreviewReading({ article }: { article: PreviewArticle }) {
  const { locale, messages: m } = useI18n();
  const [choice, choose] = useState<ArticleChoice>();
  const text = selectPreviewText(article, locale, choice ?? "platform");
  // Authored, isolated display fixture; never a real publication/translation.
  const originalResearch = !text.demonstrationTranslation && article.previewResearch;
  const doc: ReadingDocument = {
    ...(originalResearch ? { research: originalResearch } : {}),
    id: article.id, source_name: m.previewSource, original_url: article.original_url,
    original_title: article.previewVariants[article.original_language as keyof typeof article.previewVariants].title,
    original_language: article.original_language, author: "", published_at: article.published_at,
    source_updated_at: article.source_updated_at, content_version: 1, scope: originalResearch ? "research_abstract" : "title_summary",
    status: text.demonstrationTranslation ? "translated" : "original", reason: "development_fixture",
    target_language: text.language, display_language: text.language, original_available: true,
    translation_kind: text.demonstrationTranslation ? "human" : "", content: { title: text.title, summary: originalResearch ? "" : text.summary },
  };
  return <ReadingView document={doc} choice={choice} choose={choose} preview />;
}
