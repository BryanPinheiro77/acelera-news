import assert from "node:assert/strict";
import { createServer } from "node:http";
import { once } from "node:events";
import { test } from "node:test";
import { parseArticlePage } from "../src/lib/article-contract.ts";
import { forwardArticles } from "../src/lib/article-upstream.ts";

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
  const origin = `http://127.0.0.1:${server.address().port}`;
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
