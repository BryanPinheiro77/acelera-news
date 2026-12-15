import assert from "node:assert/strict";
import { test } from "node:test";
import { fetchLandingNews } from "../src/lib/landing-news.ts";

function page(count = 3, locale = "pt-BR") {
  return { reading_language: locale, next_before: null, next_cursor: null, items: Array.from({ length: count }, (_, index) => ({
    id: count - index, title: `Synthetic news ${index}`, summary: "Fictional local fixture only.",
    original_url: `https://example.invalid/news-${index}`, original_language: "en", source_name: "Synthetic fixture",
    published_at: null, source_updated_at: null, content_type: "news", topics: [], cursor_after: `fixture-${index}`,
    reading: { status: "unavailable", display_language: "en" },
  })) };
}

test("landing reads one bounded News page with a fresh localized projection", async () => {
  const saved = globalThis.fetch;
  let calls = 0;
  try {
    globalThis.fetch = async (url, options) => {
      calls++;
      assert.equal(url, "/api/articles?area=news&limit=3");
      assert.equal(options?.cache, "no-store");
      assert.ok(options?.signal);
      return Response.json(page());
    };
    const items = await fetchLandingNews("pt-BR", new AbortController().signal);
    assert.equal(calls, 1);
    assert.equal(items.length, 3);
    assert.equal(items[0].published_at, null);
    assert.equal(items[0].original_language, "en");
    assert.equal(items[0].reading?.status, "unavailable");
    globalThis.fetch = async () => Response.json(page(0));
    assert.deepEqual(await fetchLandingNews("pt-BR", new AbortController().signal), []);
  } finally { globalThis.fetch = saved; }
});

test("landing rejects failures, oversized pages, stale locales and malformed bodies instead of pretending empty", async () => {
  const saved = globalThis.fetch;
  try {
    for (const response of [new Response("Unavailable", { status: 503 }), Response.json(page(4)), Response.json(page(3, "es")), Response.json({ items: [] }), new Response("<html>")]) {
      let calls = 0;
      globalThis.fetch = async () => { calls++; return response; };
      await assert.rejects(fetchLandingNews("pt-BR", new AbortController().signal));
      assert.equal(calls, 1, "failure automatically retried");
    }
    globalThis.fetch = async (_url, options) => {
      const signal = options?.signal;
      assert.ok(signal);
      return new Promise((_resolve, reject) => { signal.addEventListener("abort", () => reject(signal.reason), { once: true }); });
    };
    const controller = new AbortController();
    const result = fetchLandingNews("pt-BR", controller.signal);
    controller.abort();
    await assert.rejects(result);
  } finally { globalThis.fetch = saved; }
});
