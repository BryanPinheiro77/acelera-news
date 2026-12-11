import assert from "node:assert/strict";
import { test } from "node:test";
import { locales } from "../src/lib/i18n/locales.ts";
import { selectPreviewText, filterPreviewArticles } from "../src/lib/preview-reading.ts";
import { previewArticles } from "../src/preview/articles.ts";

test("fictional publications have complete authored variants and preserved originals", () => {
  assert.equal(previewArticles.length, 6);
  assert.equal(new Set(previewArticles.map((article) => article.id)).size, 6);
  for (const article of previewArticles) {
    assert.equal(new URL(article.original_url).hostname, "preview.invalid");
    assert.equal(article.title, article.previewVariants[article.original_language].title);
    assert.equal(article.summary, article.previewVariants[article.original_language].summary);
    for (const locale of locales) {
      assert.ok(article.previewVariants[locale].title.trim());
      assert.ok(article.previewVariants[locale].summary.trim());
    }
  }
});

test("preview text follows the platform unless an article choice overrides it", () => {
  const originalData = JSON.stringify(previewArticles);
  for (const article of previewArticles) {
    for (const platform of locales) {
      for (const choice of ["platform", "original", ...locales]) {
        const expected = choice === "platform" ? platform : choice === "original" ? article.original_language : choice;
        const result = selectPreviewText(article, platform, choice);
        assert.equal(result.language, expected);
        assert.equal(result.title, article.previewVariants[expected].title);
        assert.equal(result.summary, article.previewVariants[expected].summary);
        assert.equal(result.demonstrationTranslation, expected !== article.original_language);
      }
    }
  }
  assert.equal(JSON.stringify(previewArticles), originalData);
});


test("fictional subject and content-type filters compose without changing source records", () => {
  const before = JSON.stringify(previewArticles);
  assert.equal(filterPreviewArticles(previewArticles, "", "all").length, 6);
  assert.equal(filterPreviewArticles(previewArticles, "IA", "all").length, 2);
  const papers = filterPreviewArticles(previewArticles, "IA", "paper");
  assert.equal(papers.length, 1);
  assert.ok(papers[0].previewTopics.includes("Ciência"));
  assert.equal(filterPreviewArticles(previewArticles, "Segurança", "paper").length, 0);
  assert.equal(filterPreviewArticles(previewArticles, "", "paper").length, 1);
  assert.equal(filterPreviewArticles(previewArticles, "", "news").length, 5);
  assert.equal(filterPreviewArticles(previewArticles, "unknown", "all").length, 0);
  assert.equal(JSON.stringify(previewArticles), before);
});
