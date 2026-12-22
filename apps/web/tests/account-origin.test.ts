import assert from "node:assert/strict";
import { test } from "node:test";
import { allowsAccountMutation, canonicalOrigin } from "../src/lib/account-origin.ts";

test("account mutations use the configured origin and a strict missing-Origin fallback", () => {
  const origin = canonicalOrigin("https://news.example.test");
  assert.ok(origin);
  for (const [requestOrigin, fetchSite, allowed] of [
    [origin, "same-origin", true],
    ["http://news.example.test", "same-origin", false],
    ["https://news.example.test:8443", "same-origin", false],
    ["https://sub.news.example.test", "same-site", false],
    ["null", "same-origin", false],
    [`${origin}/`, "same-origin", false],
    [null, "same-origin", true],
    [null, "same-site", false],
    [null, null, false],
  ] as const) {
    const headers = new Headers({ host: "news.example.test", "x-forwarded-host": "news.example.test" });
    if (requestOrigin !== null) headers.set("origin", requestOrigin);
    if (fetchSite !== null) headers.set("sec-fetch-site", fetchSite);
    assert.equal(allowsAccountMutation(headers, origin), allowed, JSON.stringify([requestOrigin, fetchSite]));
  }
  assert.equal(allowsAccountMutation(new Headers({ origin }), null), false);
});

test("account configuration is an origin without a path, credentials or fragment", () => {
  assert.equal(canonicalOrigin("http://127.0.0.1:3100"), "http://127.0.0.1:3100");
  for (const value of ["https://news.example.test/", "https://news.example.test/path", "https://a@news.example.test", "https://news.example.test#fragment", "file:///tmp", undefined]) {
    assert.equal(canonicalOrigin(value), null);
  }
});
