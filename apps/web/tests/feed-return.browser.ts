import assert from "node:assert/strict";
import { test } from "node:test";
import { browserSession, loopbackOrigin } from "./browser-session.ts";

// Tab-local fictional transport only: no Go/PG fixture, publication or provider.
const origin = loopbackOrigin(process.env.ACELERA_READING_ORIGIN ?? "http://127.0.0.1:3010");
const { browser, evaluate, close } = browserSession(origin, "/feed");
const wait = (selector: string) => browser("wait", "--selector", selector);
const activate = (selector: string) => {
  browser("focus", "--selector", selector);
  browser("keypress", "--key", "Enter");
};
const ids = () => evaluate("[...document.querySelectorAll('.article-row')].map(e=>Number(e.id.slice(8)))");
const fixture = `(() => {
  const original = window.fetch;
  window.__returnFixture = { mode: 'initial', calls: [] };
  const item = (id, selection) => ({ id, title: 'SYNTHETIC RETURN CHECK ' + id,
    summary: 'Fictional tab-local transport fixture.', source_name: 'SYNTHETIC RETURN CHECK',
    original_url: 'https://preview.invalid/return', original_language: 'en',
    published_at: null, source_updated_at: null,
    content_type: selection.get('area') === 'papers' ? 'paper' : 'news',
    topics: selection.getAll('topic'), cursor_after: 'fixture_' + id,
    reading: { status: 'unavailable', display_language: 'en' } });
  window.fetch = async (input, init) => {
    const url = String(input), state = window.__returnFixture;
    if (!url.startsWith('/api/articles')) return original(input, init);
    await new Promise(r => setTimeout(r, 0));
    if (init?.signal?.aborted) throw new DOMException('Aborted', 'AbortError');
    if (url.includes('/reading')) {
      const id = Number(url.split('/')[3]);
      return Response.json({ id, source_name: 'SYNTHETIC RETURN CHECK',
        original_url: 'https://preview.invalid/return', original_language: 'en',
        original_title: 'SYNTHETIC RETURN CHECK', author: '', published_at: null,
        source_updated_at: null, content_version: 1, scope: 'title_summary',
        status: 'original', reason: 'synthetic_fixture', target_language: 'en',
        display_language: 'en', original_available: true, translation_kind: '',
        content: { title: 'SYNTHETIC RETURN CHECK', summary: 'Fictional only.' } });
    }
    state.calls.push(url);
    if (state.mode === 'failure') return new Response('', {status: 503});
    const query = new URL(url, location.origin).searchParams;
    const cursor = query.get('cursor');
    let selected, next;
    if (state.mode === 'deep') {
      const id = cursor ? Number(cursor.slice(8)) - 1 : 2000;
      selected = [id]; next = 'fixture_' + id;
    } else if (state.mode === 'latest') { selected = [3000]; next = null; }
    else if (state.mode === 'empty') { selected = [50, 40]; next = null; }
    else { selected = cursor ? (state.mode === 'withdrawn' ? [70, 50] : [70, 60]) : [90, 80]; next = cursor ? null : 'fixture_80'; }
    return Response.json({items: selected.map(id => item(id, query)), next_before: null, next_cursor: next, reading_language: 'pt-BR'});
  };
  return true;
})()`;
const mode = (value: string) => evaluate(`(() => {window.__returnFixture.mode=${JSON.stringify(value)};window.__returnFixture.calls=[];return true})()`);
function seed() {
  browser("goto", "--url", new URL("/feed", origin).href);
  evaluate(fixture);
  activate('.site-footer a[href="/"]');
  activate('.accent-link');
  wait("#article-80");
}
function select(area: "news" | "papers", topic = false) {
  activate(`header nav button[aria-controls]:nth-child(${area === "papers" ? 2 : 1})`);
  browser("wait", "--url", area === "papers" ? "/papers" : "/feed");
  wait('main[aria-busy="false"]');
  if (topic) {
    // Changing routes can remount the header with its disclosure closed.
    const trigger = `header nav button[aria-controls]:nth-child(${area === "papers" ? 2 : 1})`;
    if (evaluate(`document.querySelector(${JSON.stringify(trigger)}).getAttribute('aria-expanded')`) !== "true") activate(trigger);
    activate('header nav [role="group"] button:nth-child(2)');
    browser("wait", "--url", "/topics/ai");
    wait('main[aria-busy="false"]');
  }
  browser("keypress", "--key", "Escape");
  wait("#article-80");
}
function openLoaded() {
  activate(".feed-pagination button"); wait("#article-60");
  activate("#article-60 h2 a"); wait(".reading-prose");
}
try {
  for (const [area, topic, path] of [["news", false, "/feed"], ["papers", false, "/papers"], ["news", true, "/topics/ai"], ["papers", true, "/topics/ai?area=papers"]] as const) {
    await test(`visible return and Back preserve ${path} and its filtered window`, () => {
      seed(); select(area, topic); openLoaded();
      assert.equal(evaluate("document.querySelector('.reading-back').getAttribute('href')"), path);
      mode("withdrawn"); activate(".reading-back"); wait("#article-70");
      assert.deepEqual(ids(), [90, 80, 70]);
      assert.equal(evaluate("document.activeElement.id"), "feed-title");
      assert.equal(evaluate("location.pathname+location.search"), path);
      const calls = evaluate("window.__returnFixture.calls");
      assert.ok(Array.isArray(calls) && calls.every((url: unknown) => typeof url === "string"));
      assert.ok(calls.every(url => url.includes(`area=${area}`) && (!topic || url.includes("topic=ai"))));
      assert.ok(calls.some(url => url.includes("cursor=fixture_80")));
      mode("initial"); activate("#article-70 h2 a"); wait(".reading-prose");
      mode("empty"); browser("back"); wait(".feed-empty");
      assert.deepEqual(ids(), []);
      assert.equal(evaluate("location.pathname+location.search"), path);
    });
  }
  await test("failed topic return retries the same selection; capped recovery focuses its heading", () => {
    seed(); select("papers", true); openLoaded(); mode("failure");
    activate(".reading-back"); wait(".feed-recovery-actions");
    assert.deepEqual(ids(), []);
    mode("deep"); activate(".feed-recovery-actions button:first-child"); wait(".feed-recovery-actions");
    assert.equal(evaluate("window.__returnFixture.calls.length"), 50);
    mode("latest"); activate(".feed-recovery-actions button:last-child"); wait("#article-3000");
    assert.deepEqual(ids(), [3000]);
    assert.deepEqual(evaluate("window.__returnFixture.calls"), ["/api/articles?area=papers&topic=ai"]);
    assert.equal(evaluate("document.activeElement.id"), "feed-title");
    assert.equal(evaluate("location.pathname+location.search"), "/topics/ai?area=papers");
  });
  await test("News does not consume a saved Papers window and direct entry falls back to News", () => {
    seed(); select("papers", true); openLoaded(); mode("initial");
    activate("header .wordmark"); wait("#article-80");
    assert.deepEqual(ids(), [90, 80]);
    assert.deepEqual(evaluate("window.__returnFixture.calls"), ["/api/articles?area=news&order=date"]);
    browser("goto", "--url", new URL("/articles/60", origin).href);
    wait(".reading-back");
    assert.equal(evaluate("document.querySelector('.reading-back').getAttribute('href')"), "/feed");
  });
} finally { close(); }
