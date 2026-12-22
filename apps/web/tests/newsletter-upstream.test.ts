import assert from "node:assert/strict";
import test from "node:test";
import { forwardNewsletter } from "../src/lib/newsletter-upstream.ts";

test("newsletter relay keeps credentials in bounded bodies and sanitizes upstream failures", async () => {
  const original = globalThis.fetch;
  let calls = 0;
  globalThis.fetch = async (url, init) => {
    calls++;
    assert.equal(String(url), "https://api.fixture.invalid/v1/newsletter/confirm");
    assert.equal(new Headers(init?.headers).get("origin"), "https://site.fixture.invalid");
    assert.equal(new Headers(init?.headers).has("cookie"), false);
    assert.ok(init?.body instanceof Uint8Array);
    assert.equal(new TextDecoder().decode(init.body), '{"token":"synthetic-only"}');
    return Response.json({ error: "sensitive-provider-details" }, { status: 500 });
  };
  try {
    const request = () => new Request("https://site.fixture.invalid/api/newsletter/confirm", { method: "POST", headers: { Origin: "https://site.fixture.invalid", "Content-Type": "application/json", Cookie: "private=session" }, body: '{"token":"synthetic-only"}' });
    const response = await forwardNewsletter(request(), "confirm", "https://api.fixture.invalid", "https://site.fixture.invalid");
    assert.equal(response.status, 503);
    assert.equal(response.headers.get("cache-control"), "no-store");
    assert.deepEqual(await response.json(), { error: "unavailable" });
    const foreign = request(); foreign.headers.set("origin", "https://foreign.invalid");
    assert.equal((await forwardNewsletter(foreign, "confirm", "https://api.fixture.invalid", "https://site.fixture.invalid")).status, 403);
    const oversized = new Request("https://site.fixture.invalid/api/newsletter/confirm", { method: "POST", headers: { Origin: "https://site.fixture.invalid", "Content-Type": "application/json" }, body: "x".repeat(2049) });
    assert.equal((await forwardNewsletter(oversized, "confirm", "https://api.fixture.invalid", "https://site.fixture.invalid")).status, 503);
    assert.equal(calls, 1);
  } finally { globalThis.fetch = original; }
});

test("newsletter status is fail-closed and never forwards an upstream body", async () => {
  const original = globalThis.fetch;
  try {
    for (const raw of ['{"enabled":true}', '{"enabled":"true"}', "x".repeat(1025)]) {
      globalThis.fetch = async () => new Response(raw);
      const response = await forwardNewsletter(new Request("https://site.fixture.invalid/api/newsletter/status"), "status", "https://api.fixture.invalid", "https://site.fixture.invalid");
      assert.deepEqual(await response.json(), { enabled: raw === '{"enabled":true}' });
    }
  } finally { globalThis.fetch = original; }
});

test("newsletter relay compares the browser origin with the canonical site origin", async () => {
  const original = globalThis.fetch;
  let calls = 0;
  globalThis.fetch = async (_url, init) => {
    calls++;
    assert.equal(new Headers(init?.headers).get("origin"), "https://site.fixture.invalid");
    return new Response(null, { status: 202 });
  };
  try {
    const post = (origin: string) => new Request("https://site.fixture.invalid/api/newsletter/subscribe", { method: "POST", headers: { Origin: origin, "Content-Type": "application/json" }, body: '{"email":"reader@fixture.invalid","consent":true}' });
    assert.equal((await forwardNewsletter(post("https://site.fixture.invalid"), "subscribe", "https://api.fixture.invalid", "https://site.fixture.invalid/")).status, 202);
    assert.equal((await forwardNewsletter(post("https://site.fixture.invalid"), "subscribe", "https://api.fixture.invalid", "https://SITE.fixture.invalid:443")).status, 202);
    assert.equal((await forwardNewsletter(post("https://foreign.invalid"), "subscribe", "https://api.fixture.invalid", "https://site.fixture.invalid/")).status, 403);
    assert.equal(calls, 2);
  } finally { globalThis.fetch = original; }
});
