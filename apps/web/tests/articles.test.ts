import assert from "node:assert/strict";
import { createServer } from "node:http";
import { once } from "node:events";
import { test } from "node:test";
import { parseArticlePage } from "../src/lib/article-contract.ts";
import { clientAddress, forwardArticles, forwardReading } from "../src/lib/article-upstream.ts";

// Isolated transport fixtures, never loaded by the product or development database.
const article = {
  id: 2, title: "Synthetic article — transport test only", summary: "Synthetic summary.",
  original_url: "https://publisher.invalid/article", original_language: "en",
  source_name: "Synthetic publisher", published_at: null, source_updated_at: null,
};

test("projects display fields, preserves missing dates and rejects unsafe links/IDs", () => {
  const result = parseArticlePage({ items: [{ ...article, internal_field: "not for display" }], next_before: "2" });
  assert.deepEqual(result, { items: [article], next_before: "2" });
  for (const patch of [{ original_url: "javascript:alert(1)" }, { id: 9007199254740992 }, { published_at: "yesterday" }]) {
    assert.throws(() => parseArticlePage({ items: [{ ...article, ...patch }], next_before: null }));
  }
  assert.throws(() => parseArticlePage({ items: [article, article], next_before: null }));
  assert.throws(() => parseArticlePage({ items: [], next_before: "../../private" }));
});

test("keeps a paper's arXiv announcement only when it is a real date", () => {
  const announced = "2026-12-22T05:00:00Z";
  assert.equal(parseArticlePage({ items: [{ ...article, announced_at: announced }], next_before: null }).items[0].announced_at, announced);
  assert.equal(parseArticlePage({ items: [{ ...article, announced_at: "soon" }], next_before: null }).items[0].announced_at, undefined);
  assert.equal(parseArticlePage({ items: [{ ...article, announced_at: 7 }], next_before: null }).items[0].announced_at, undefined);
});

test("keeps only known confirmation labels", () => {
  for (const confirmation of ["confirmed", "reported", "official"] as const) {
    assert.equal(parseArticlePage({ items: [{ ...article, confirmation }], next_before: null }).items[0].confirmation, confirmation);
  }
  assert.equal(parseArticlePage({ items: [{ ...article, confirmation: "verified" }], next_before: null }).items[0].confirmation, undefined);
});

test("keeps well-formed grouped reports from other sources, at most five", () => {
  const good = { id: 9, source_name: "Synthetic outlet B", url: "https://fixture.invalid/9" };
  const page = parseArticlePage({ items: [{ ...article, also_in: [good, { ...good, id: 0 }, { ...good, id: 10, url: "javascript:alert(1)" },
    { ...good, id: 11, url: "https://user:pass@fixture.invalid/" }, { ...good, id: 12, source_name: " " }] }], next_before: null });
  assert.deepEqual(page.items[0].also_in, [good]);
  const many = Array.from({ length: 7 }, (_, i) => ({ ...good, id: i + 1 }));
  assert.equal(parseArticlePage({ items: [{ ...article, also_in: many }], next_before: null }).items[0].also_in?.length, 5);
  assert.equal(parseArticlePage({ items: [{ ...article, also_in: [] }], next_before: null }).items[0].also_in, undefined);
  assert.equal(parseArticlePage({ items: [{ ...article, also_in: "x" }], next_before: null }).items[0].also_in, undefined);
});

test("projects stored translations and keeps original fields for each fallback state", () => {
  const projection = {
    status: "translated", display_language: "pt-BR", translation_kind: "machine",
    content: { title: "Título sintético", summary: "Resumo sintético" },
  };
  const page = (reading: unknown) => ({ items: [{ ...article, reading }], next_before: null, reading_language: "pt-BR" });
  assert.deepEqual(parseArticlePage(page(projection), false, "pt-BR"), page(projection));
  for (const status of ["original", "queued", "pending", "failed", "unavailable"]) {
    const fallback = { status, display_language: "en" };
    assert.deepEqual(parseArticlePage(page(fallback)), page(fallback));
    assert.throws(() => parseArticlePage(page({ ...fallback, content: projection.content })));
  }
  assert.throws(() => parseArticlePage(page(projection), false, "es"));
  assert.throws(() => parseArticlePage(page({ ...projection, translation_kind: "unknown" })));
  assert.throws(() => parseArticlePage(page(undefined)));
});

test("article proxy uses the server locale and requires a matching upstream projection", async (t) => {
  let echo: string | undefined = "pt-BR";
  const server = createServer((request, response) => {
    assert.equal(request.url, "/v1/articles?limit=20&language=pt-BR");
    assert.equal(request.headers.cookie, undefined);
    response.setHeader("Content-Type", "application/json");
    response.end(JSON.stringify({ items: [], next_before: null, reading_language: echo }));
  });
  server.listen(0, "127.0.0.1");
  await once(server, "listening");
  t.after(() => { server.closeAllConnections(); server.close(); });
  const request = new Request("http://web.invalid/api/articles?limit=20&language=es&choice=original",
    { headers: { cookie: "synthetic=private" } });
  const address = server.address();
  assert.ok(address && typeof address === "object");
  const origin = `http://127.0.0.1:${address.port}`;
  const success = await forwardArticles(request, origin, "pt-BR");
  assert.equal(success.status, 200);
  assert.equal((await success.json()).reading_language, "pt-BR");
  for (echo of ["es", undefined]) {
    assert.equal((await forwardArticles(request, origin, "pt-BR")).status, 503);
  }
});

test("localized feed proxy fits fifty bounded translations and still rejects oversized responses", async (t) => {
  const title = "<".repeat(500);
  const summary = "&".repeat(1000);
  const reading = { status: "translated", display_language: "pt-BR", translation_kind: "human", content: { title, summary } };
  const original_url = `https://publisher.invalid/${"a".repeat(4000)}`;
  const page = {
    items: Array.from({ length: 50 }, (_, index) => ({ ...article, id: 50 - index, original_url, title, summary, reading })),
    next_before: null,
    reading_language: "pt-BR",
  };
  // Match Go's JSON escapes for these characters as well as its character counts.
  let body = JSON.stringify(page).replaceAll("<", "\\u003c").replaceAll("&", "\\u0026");
  assert.ok(Buffer.byteLength(body) > 1024 * 1024);
  const server = createServer((_request, response) => {
    response.setHeader("Content-Type", "application/json");
    response.end(body);
  });
  server.listen(0, "127.0.0.1");
  await once(server, "listening");
  t.after(() => { server.closeAllConnections(); server.close(); });
  const request = new Request("http://web.invalid/api/articles?limit=50");
  const address = server.address();
  assert.ok(address && typeof address === "object");
  const origin = `http://127.0.0.1:${address.port}`;
  const success = await forwardArticles(request, origin, "pt-BR");
  assert.equal(success.status, 200);
  assert.deepEqual(await success.json(), page);
  body = JSON.stringify({ ...page, padding: "x".repeat(3 * 1024 * 1024 / 2) });
  assert.equal((await forwardArticles(request, origin, "pt-BR")).status, 503);
});

test("forwards only article query fields, never cookies or upstream failures", async (t) => {
  let mode = "success";
  const server = createServer((request, response) => {
    assert.equal(request.url, "/v1/articles?limit=20&before=3");
    assert.equal(request.headers.cookie, undefined);
    response.setHeader("Content-Type", "application/json");
    if (mode === "failure") { response.writeHead(503); response.end('{"secret":"synthetic-private-diagnostic"}'); }
    else if (mode === "invalid") { response.writeHead(400); response.end("private validation details"); }
    else if (mode === "shape") response.end('{"items":null}');
    else if (mode === "oversized") response.end(JSON.stringify({ padding: "x".repeat(1024 * 1024) }));
    else response.end(JSON.stringify({ items: [article], next_before: null }));
  });
  server.listen(0, "127.0.0.1");
  await once(server, "listening");
  t.after(() => { server.closeAllConnections(); server.close(); });
  const address = server.address();
  assert.ok(address && typeof address === "object");
  const origin = `http://127.0.0.1:${address.port}`;
  const request = () => new Request("http://web.invalid/api/articles?limit=20&before=3&target=private", { headers: { cookie: "synthetic=private" } });
  const success = await forwardArticles(request(), origin);
  assert.equal(success.status, 200);
  assert.equal(success.headers.get("cache-control"), "no-store");
  assert.deepEqual(await success.json(), { items: [article], next_before: null });
  for (mode of ["failure", "shape", "oversized"]) {
    const response = await forwardArticles(request(), origin);
    assert.equal(response.status, 503);
    assert.deepEqual(await response.json(), { error: "articles_unavailable" });
  }
  mode = "invalid";
  assert.equal((await forwardArticles(request(), origin)).status, 400);
  assert.equal((await forwardArticles(request(), "http://user:password@internal.invalid")).status, 503);
  const controller = new AbortController(); controller.abort();
  assert.equal((await forwardArticles(new Request(request(), { signal: controller.signal }), origin)).status, 503);
});

test("article and reading proxies forward only bounded retry delays on 503", async (t) => {
  let retry = "1";
  let status = 503;
  const server = createServer((_request, response) => {
    response.writeHead(status, { "Retry-After": retry, "X-Internal": "private-proxy-metadata" });
    response.end('{"private":"synthetic diagnostic"}');
  });
  server.listen(0, "127.0.0.1");
  await once(server, "listening");
  t.after(() => { server.closeAllConnections(); server.close(); });
  const address = server.address();
  assert.ok(address && typeof address === "object");
  const origin = `http://127.0.0.1:${address.port}`;
  const request = new Request("http://web.invalid/api/articles");
  const forwarders = [
    { send: () => forwardArticles(request, origin), error: "articles_unavailable" },
    { send: () => forwardReading(request, origin, "1", "pt-BR"), error: "reading_unavailable" },
  ];
  for (const { send, error } of forwarders) {
    for (const [upstreamStatus, value, expected, downstream] of [
      [503, "1", "1", 503],
      [503, "60", "60", 503],
      [503, "61", null, 503],
      [503, "Wed, 21 Oct 2026 07:28:00 GMT", null, 503],
      [502, "1", null, 503],
      [429, "3", "3", 429],
      [429, "999", null, 429],
    ] as const) {
      retry = value;
      status = upstreamStatus;
      const response = await send();
      assert.equal(response.status, downstream);
      assert.equal(response.headers.get("retry-after"), expected);
      assert.equal(response.headers.get("cache-control"), "no-store");
      assert.equal(response.headers.get("x-internal"), null);
      assert.deepEqual(await response.json(), { error: downstream === 429 ? "rate_limited" : error });
    }
  }
});

test("forwards only a plain client address from the edge proxy", async (t) => {
  const seen: (string | undefined)[] = [];
  const server = createServer((request, response) => {
    seen.push(request.headers["x-acelera-client"] as string | undefined);
    response.writeHead(503);
    response.end();
  });
  server.listen(0, "127.0.0.1");
  await once(server, "listening");
  t.after(() => { server.closeAllConnections(); server.close(); });
  const address = server.address();
  assert.ok(address && typeof address === "object");
  const origin = `http://127.0.0.1:${address.port}`;
  const withForwarded = (value?: string) => new Request("http://web.invalid/api/articles", value ? { headers: { "x-forwarded-for": value } } : {});
  await forwardArticles(withForwarded("198.51.100.7"), origin);
  await forwardReading(withForwarded("10.0.0.1, 2001:db8::5"), origin, "1", "pt-BR");
  await forwardArticles(withForwarded("<script>"), origin);
  await forwardArticles(withForwarded(), origin);
  assert.deepEqual(seen, ["198.51.100.7", "2001:db8::5", undefined, undefined]);
  assert.equal(clientAddress(withForwarded("not an address")), null);
});
