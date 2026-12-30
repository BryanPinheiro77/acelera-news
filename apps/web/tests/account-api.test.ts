import assert from "node:assert/strict";
import { test } from "node:test";
import { accountAPIFor } from "../src/lib/account-api.ts";

// #235: the reader's address reaches Go only through x-acelera-client, which
// Go uses for per-client limits; page reads send none.
test("account calls forward the client address when there is one", async () => {
  const seen: Headers[] = [];
  const original = globalThis.fetch;
  globalThis.fetch = (async (_input: RequestInfo | URL, init?: RequestInit) => {
    seen.push(new Headers(init?.headers));
    return new Response(null, { status: 202 });
  }) as typeof fetch;
  try {
    await accountAPIFor("203.0.113.7")("register", "POST", { email: "reader@example.test" });
    await accountAPIFor(null)("session", "GET", undefined, "A".repeat(43));
  } finally {
    globalThis.fetch = original;
  }
  assert.equal(seen[0].get("x-acelera-client"), "203.0.113.7");
  assert.equal(seen[1].get("x-acelera-client"), null);
  assert.equal(seen[1].get("authorization"), `Bearer ${"A".repeat(43)}`);
});
