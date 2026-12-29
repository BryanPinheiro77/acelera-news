import assert from "node:assert/strict";
import { test } from "node:test";
import { fetchArticleWindow, sameArticles } from "../src/lib/feed-refresh.ts";

const article = (id: number) => ({ id, title: `Synthetic ${id}`, summary: "Synthetic refresh test only", original_url: `https://publisher.invalid/${id}`, original_language: "en", source_name: "Synthetic publisher", published_at: null, source_updated_at: null });

test("refresh rereads the loaded range, including removals and corrected text", async (t) => {
  const requests: string[] = [];
  t.mock.method(globalThis, "fetch", async (url: Parameters<typeof fetch>[0], options?: RequestInit) => {
    requests.push(String(url));
    assert.equal(options?.cache, "no-store");
    assert.ok(options?.signal);
    return Response.json(requests.length === 1
      ? { items: [article(5), article(4)], next_before: "4" }
      : { items: [{ ...article(3), title: "Synthetic corrected title" }, article(1)], next_before: null });
  });
  const result = await fetchArticleWindow({ id: 1 }, new AbortController().signal);
  assert.deepEqual(requests, ["/api/articles", "/api/articles?before=4"]);
  assert.deepEqual(result.items.map((item) => item.id), [5, 4, 3, 1]);
  assert.equal(result.items[2].title, "Synthetic corrected title");
  assert.equal(sameArticles(result, structuredClone(result)), true);
  assert.equal(sameArticles(result, { ...result, items: result.items.slice(1) }), false);
});

test("first-page refresh stays bounded and failures never become an empty success", async (t) => {
  const mock = t.mock.method(globalThis, "fetch", async () => Response.json({ items: [article(5)], next_before: "5" }));
  const result = await fetchArticleWindow(null, new AbortController().signal);
  assert.equal(mock.mock.callCount(), 1);
  assert.equal(result.next_before, "5");
  mock.mock.mockImplementation(async () => new Response(null, { status: 503 }));
  await assert.rejects(fetchArticleWindow({ id: 1 }, new AbortController().signal));
  mock.mock.mockImplementation(async () => Response.json({ items: [article(2), article(3)], next_before: "2" }));
  await assert.rejects(fetchArticleWindow({ id: 1 }, new AbortController().signal), /order/);
});

test("refresh rejects non-progressing pages and stops after fifty requests", async (t) => {
  const mock = t.mock.method(globalThis, "fetch", async () => Response.json({ items: [article(8)], next_before: "8" }));
  await assert.rejects(fetchArticleWindow({ id: 1 }, new AbortController().signal), /order|pagination/);
  let calls = 0;
  mock.mock.mockImplementation(async () => {
    const id = 1000 - calls++;
    return Response.json({ items: [article(id)], next_before: String(id) });
  });
  await assert.rejects(fetchArticleWindow({ id: 1 }, new AbortController().signal), /window exceeded/);
  assert.equal(calls, 50);
});

test("refresh does not grow into unread older rows or skip them in pagination", async (t) => {
  t.mock.method(globalThis, "fetch", async () => Response.json({ items: [article(5), article(4), article(2), article(1)], next_before: null }));
  const result = await fetchArticleWindow({ id: 3 }, new AbortController().signal);
  assert.deepEqual(result.items.map((item) => item.id), [5, 4]);
  assert.equal(result.next_before, "4");
});

test("legacy refresh keeps an empty loaded range separate from unread older rows", async(t)=>{
  t.mock.method(globalThis,"fetch",async()=>Response.json({items:[article(4),article(3)],next_before:null}));
  const result=await fetchArticleWindow({ id: 5 },new AbortController().signal);
  assert.deepEqual(result,{items:[],next_before:"5"});
});

test("refresh detects a ready translation at the same ID and rejects an obsolete locale", async (t) => {
  const pending = { status: "pending", display_language: "en" };
  const ready = {
    status: "translated", display_language: "pt-BR", translation_kind: "human",
    content: { title: "Título sintético", summary: "Resumo sintético" },
  };
  const page = (reading: unknown, reading_language = "pt-BR") => ({
    items: [{ ...article(5), reading }], next_before: null, reading_language,
  });
  const fetch = t.mock.method(globalThis, "fetch", async () => Response.json(page(pending)));
  const signal = new AbortController().signal;
  const first = await fetchArticleWindow(null, signal, undefined, undefined, "pt-BR");
  fetch.mock.mockImplementation(async () => Response.json(page(ready)));
  const updated = await fetchArticleWindow(null, signal, undefined, undefined, "pt-BR");
  assert.equal(first.items[0].id, updated.items[0].id);
  assert.equal(sameArticles(first, updated), false);
  fetch.mock.mockImplementation(async () => Response.json(page(pending, "es")));
  await assert.rejects(fetchArticleWindow(null, signal, undefined, undefined, "pt-BR"), /Invalid feed locale/);
});

test("returning to a loaded window rereads withdrawn rows and fails closed on partial recovery", async (t) => {
  const mock = t.mock.method(globalThis, "fetch", async (url: Parameters<typeof globalThis.fetch>[0]) => {
    if (String(url).includes("before=")) return Response.json({ items: [article(2)], next_before: null });
    return Response.json({ items: [article(5), article(4)], next_before: "4" });
  });
  const result = await fetchArticleWindow({ id: 3 }, new AbortController().signal);
  assert.deepEqual(result.items.map((item) => item.id), [5, 4]);
  assert.equal(result.next_before, "4");
  assert.equal(mock.mock.callCount(), 2);
  mock.mock.mockImplementation(async (url: Parameters<typeof globalThis.fetch>[0]) => String(url).includes("before=")
    ? new Response(null, { status: 503 })
    : Response.json({ items: [article(5)], next_before: "5" }));
  await assert.rejects(fetchArticleWindow({ id: 3 }, new AbortController().signal));
});


test("a capped deep-window failure can recover with a fresh latest-page read", async (t) => {
  let calls = 0;
  const mock = t.mock.method(globalThis, "fetch", async () => {
    const id = 2000 - calls++;
    return Response.json({ items: [article(id)], next_before: String(id) });
  });
  await assert.rejects(fetchArticleWindow({ id: 1 }, new AbortController().signal), /window exceeded/);
  assert.equal(calls, 50);
  mock.mock.mockImplementation(async (url: Parameters<typeof globalThis.fetch>[0]) => {
    assert.equal(String(url), "/api/articles");
    return Response.json({ items: [article(3000)], next_before: "3000" });
  });
  const latest = await fetchArticleWindow(null, new AbortController().signal);
  assert.deepEqual(latest.items.map((item) => item.id), [3000]);
  assert.equal(mock.mock.callCount(), 51);
});

test("the feed orders by feed_at before ID and refreshes down to a dated boundary (ADR 0063)", async (t) => {
  const dated = (id: number, feed_at: string) => ({ ...article(id), feed_at });
  // A low ID collected late but dated newest comes first; equal dates fall back to ID.
  t.mock.method(globalThis, "fetch", async () => Response.json({ items: [
    dated(2, "2026-12-23T10:00:00Z"), dated(9, "2026-12-22T10:00:00Z"), dated(7, "2026-12-22T10:00:00Z"), dated(8, "2026-12-01T00:00:00Z"),
  ], next_before: null }));
  const result = await fetchArticleWindow({ id: 7, feed_at: "2026-12-22T10:00:00Z" }, new AbortController().signal);
  assert.deepEqual(result.items.map((item) => item.id), [2, 9, 7]);
  assert.equal(result.items[0].feed_at, "2026-12-23T10:00:00Z");
  assert.equal(result.next_before, "7");
});

test("a page whose feed dates go backwards is rejected", async (t) => {
  const dated = (id: number, feed_at: string) => ({ ...article(id), feed_at });
  t.mock.method(globalThis, "fetch", async () => Response.json({ items: [dated(9, "2026-12-01T00:00:00Z"), dated(2, "2026-12-23T00:00:00Z")], next_before: null }));
  await assert.rejects(fetchArticleWindow(null, new AbortController().signal), /order/);
});
