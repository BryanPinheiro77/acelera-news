import assert from "node:assert/strict";
import { test } from "node:test";
import { allowsAdminMutation } from "../src/lib/admin-origin.ts";

const site = "https://aceleranews.com.br/";
const request = (values: Record<string, string>) => new Headers(values);

test("admin mutations accept only the canonical site origin", () => {
  assert.equal(allowsAdminMutation(request({ origin: "https://aceleranews.com.br" }), site), true);
  assert.equal(allowsAdminMutation(request({ "sec-fetch-site": "same-origin" }), site), true);
  const rejected: Record<string, string>[] = [
    { origin: "https://evil.example" }, { origin: "null" }, { origin: "http://aceleranews.com.br" },
    { origin: "https://www.aceleranews.com.br" }, { origin: "https://aceleranews.com.br:8443" },
    { "sec-fetch-site": "cross-site" }, {},
  ];
  for (const headers of rejected) assert.equal(allowsAdminMutation(request(headers), site), false, JSON.stringify(headers));
  assert.equal(allowsAdminMutation(request({ origin: "https://aceleranews.com.br" }), undefined), false);
  assert.equal(allowsAdminMutation(request({ origin: "https://aceleranews.com.br" }), "not a url"), false);
});
