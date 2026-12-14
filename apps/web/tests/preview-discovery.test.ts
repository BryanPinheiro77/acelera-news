import assert from "node:assert/strict";
import { test } from "node:test";
import { matchesPreview, previewTopics } from "../src/lib/preview-discovery.ts";
import { previewArticles } from "../src/preview/articles.ts";

test("preview areas separate news and papers, including papers outside AI", () => {
  assert.equal(previewArticles.filter((article) => matchesPreview(article, "news", [])).length, 5);
  assert.equal(previewArticles.filter((article) => matchesPreview(article, "papers", [])).length, 1);
  const paper: typeof previewArticles[number] = { ...previewArticles[0], previewContentType: "paper", previewTopics: ["Segurança"] };
  assert.equal(matchesPreview(paper, "papers", ["security"]), true);
  assert.equal(matchesPreview(paper, "news", ["security"]), false);
  assert.equal(matchesPreview(paper, "papers", ["ai"]), false);
});

test("preview topics use OR within the selected area and do not mutate fixtures", () => {
  const before = JSON.stringify(previewArticles);
  const security = previewArticles.find((article) => article.previewTopics.includes("Segurança"));
  assert.ok(security);
  assert.equal(matchesPreview(security, "news", ["ai", "security"]), true);
  assert.equal(matchesPreview(security, "papers", ["ai", "security"]), false);
  assert.equal(matchesPreview(security, "news", ["science", "web"]), false);
  assert.equal(matchesPreview(security, "news", previewTopics.map((topic) => topic.id)), true);
  assert.equal(JSON.stringify(previewArticles), before);
});
