import assert from "node:assert/strict";
import { test } from "node:test";
import { indexable } from "../src/lib/indexing.ts";

test("only an HTTPS domain is indexable", () => {
  assert.equal(indexable("https://noticias.example.com"), true);
  for (const url of [undefined, "", "http://noticias.example.com", "http://203.0.113.5", "https://203.0.113.5", "https://[2001:db8::1]", "https://localhost", "not a url"]) {
    assert.equal(indexable(url), false, String(url));
  }
});
