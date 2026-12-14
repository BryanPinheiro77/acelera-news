import assert from "node:assert/strict";
import { test } from "node:test";
import { locales } from "../src/lib/i18n/locales.ts";
import { selectPreviewText } from "../src/lib/preview-reading.ts";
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
      for (const choice of ["platform", "original", ...locales] as const) {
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
