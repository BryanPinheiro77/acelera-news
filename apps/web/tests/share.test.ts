import assert from "node:assert/strict";
import { test } from "node:test";
import { shareLinks } from "../src/lib/share.ts";

test("share links carry the encoded canonical URL and title to each network", () => {
  const url = "https://aceleranews.com.br/articles/42";
  const links = Object.fromEntries(shareLinks(url, "Título & teste #1").map((link) => [link.name, new URL(link.href)]));
  assert.deepEqual(Object.keys(links), ["WhatsApp", "LinkedIn", "X"]);
  assert.equal(links.WhatsApp.origin, "https://wa.me");
  assert.equal(links.WhatsApp.searchParams.get("text"), `Título & teste #1 ${url}`);
  assert.equal(links.LinkedIn.searchParams.get("url"), url);
  assert.equal(links.X.origin, "https://x.com");
  assert.equal(links.X.searchParams.get("text"), "Título & teste #1");
  assert.equal(links.X.searchParams.get("url"), url);
});
