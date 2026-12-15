import assert from "node:assert/strict";
import { test } from "node:test";
import { isNewRelease, markUnsafeToReload, resetReloadSafety, safeToReload, saveRestore, takeRestore } from "../src/lib/release-watch.ts";

const a = "a".repeat(40);
const b = "b".repeat(40);

test("only a different full release SHA counts as new", () => {
  assert.equal(isNewRelease(a, b), true);
  assert.equal(isNewRelease(a, a), false);
  assert.equal(isNewRelease("", b), false); // Development builds never reload.
  for (const served of ["", "latest", b.slice(1), 42, null, undefined]) assert.equal(isNewRelease(a, served), false);
});

test("loaded older pages or unsaved typing block a reload", () => {
  resetReloadSafety();
  assert.equal(safeToReload(null), true);
  assert.equal(safeToReload({ tagName: "BUTTON" }), true);
  assert.equal(safeToReload({ tagName: "input", value: "" }), true);
  assert.equal(safeToReload({ tagName: "INPUT", value: "kubernetes" }), false);
  assert.equal(safeToReload({ tagName: "TEXTAREA", value: "draft" }), false);
  markUnsafeToReload();
  assert.equal(safeToReload(null), false);
  resetReloadSafety();
});

test("restores the reading position once, for the same page, within an hour", () => {
  const values = new Map<string, string>();
  const store = { getItem: (k: string) => values.get(k) ?? null, setItem: (k: string, v: string) => void values.set(k, v), removeItem: (k: string) => void values.delete(k) };
  saveRestore(store, "https://site.invalid/feed?topic=ai", 1234.6, 1_000);
  assert.equal(takeRestore(store, "https://site.invalid/feed?topic=ai", 2_000), 1235);
  assert.equal(takeRestore(store, "https://site.invalid/feed?topic=ai", 3_000), null);
  saveRestore(store, "https://site.invalid/feed", 10, 1_000);
  assert.equal(takeRestore(store, "https://site.invalid/other", 2_000), null);
  saveRestore(store, "https://site.invalid/feed", 10, 1_000);
  assert.equal(takeRestore(store, "https://site.invalid/feed", 1_000 + 61 * 60_000), null);
  values.set("acelera-release-restore", "{not json");
  assert.equal(takeRestore(store, "https://site.invalid/feed", 2_000), null);
});
