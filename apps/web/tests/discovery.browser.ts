import assert from "node:assert/strict";
import { test } from "node:test";
import { parseArticlePage } from "../src/lib/article-contract.ts";
import { browserSession,loopbackOrigin } from "./browser-session.ts";

// Requires an explicitly prepared synthetic Go/PG fixture, never real content.
const origin=loopbackOrigin(process.env.ACELERA_DISCOVERY_ORIGIN ?? "http://127.0.0.1:3002");
const fixture=loopbackOrigin(process.env.ACELERA_DISCOVERY_FIXTURE_ORIGIN ?? "http://127.0.0.1:8082");
const fixtureResponse=await fetch(new URL("/api/articles?area=news",origin));
assert.equal(fixtureResponse.status,200,"Start the isolated Go/PostgreSQL fixture before running this suite");
const page=parseArticlePage(await fixtureResponse.json(),true);
assert.ok(Array.isArray(page.items) && page.items.length===20 && page.items.every(item=>item.source_name==="Fictional publisher — UI fixture" && item.title.startsWith("Synthetic publication")),"Prepare the isolated synthetic fixture before running this suite");
const {browser,evaluate,close}=browserSession(origin,"/feed");
const go=(path: string)=>browser("goto","--url",new URL(path,origin).href);
const waitRows=()=>browser("wait","--selector",".article-row");
const rows=()=>{
  const count=evaluate("document.querySelectorAll('.article-row').length");
  assert.ok(typeof count === "number");
  return count;
};

try {
  await test("real Go filtering paginates without duplicate cards",()=>{
    go("/feed");waitRows();
    assert.equal(rows(),20);
    browser("click","--selector",".feed-pagination button");
    browser("wait","--selector",".article-row:nth-child(21)");
    const ids=evaluate("[...document.querySelectorAll('.article-row')].map(e=>Number(e.id.slice(8)))");
    assert.ok(Array.isArray(ids) && ids.every((id: unknown) => typeof id === "number"));
    assert.ok(ids.length>20);
    assert.equal(new Set(ids).size,ids.length);
    assert.deepEqual(ids,[...ids].sort((a,b)=>b-a));
  });
  await test("hover and selection navigate to a paper topic page with canonical URLs",()=>{
    go("/feed");waitRows();
    browser("viewport","--width","1440","--height","950");
    browser("hover","--selector","nav button[aria-controls]:nth-child(2)");
    assert.equal(evaluate("location.pathname"),"/feed");
    browser("click","--selector","nav [role=group] button:nth-child(3)");
    browser("wait","--url","/topics/security?area=papers");
    browser("wait","--selector",'.article-topics a[href$="?area=papers"]');
    assert.ok(rows()>0);
    assert.equal(evaluate("[...document.querySelectorAll('.article-row .article-meta:first-child')].every(e=>e.textContent.startsWith('Papers'))"),true);
    browser("back");browser("wait","--url","/feed");
  });
  await test("empty intersections and invalid URL filters are distinct",()=>{
    go("/topics/ai?area=papers");browser("wait","--selector",".feed-empty");
    assert.equal(rows(),0);
    assert.equal(evaluate("!!document.querySelector('.feed-empty[role=alert]')"),false);
    go("/feed?topic=invalid");browser("wait","--selector",".feed-empty[role=alert]");
    assert.equal(rows(),0);
  });
  await test("changing filters ignores a late response from the previous selection",()=>{
    go("/feed");waitRows();
    evaluate(`(()=>{
      const original=window.fetch;
      window.__fixtureFetch=original;
      window.fetch=async(...args)=>{
        const url=String(args[0]);
        if(url==='/api/articles?area=news&topic=ai'){
          const response=await original(args[0]);
          const release=new Promise(resolve=>{window.__fixtureRelease=resolve});
          document.body.dataset.fixtureLate='started';
          await release;
          document.body.dataset.fixtureLate='done';
          return response;
        }
        return original(...args);
      };
      return true;
    })()`);
    try {
      browser("hover","--selector","nav button[aria-controls]:first-child");
      browser("click","--selector","nav [role=group] button:nth-child(2)");
      browser("wait","--selector","body[data-fixture-late=started]");
      browser("mouse","move","--x","1400","--y","900");
      browser("hover","--selector","nav button[aria-controls]:first-child");
      browser("click","--selector","nav [role=group] button:first-child");
      browser("wait","--url","/feed");waitRows();
      evaluate("(()=>{window.__fixtureRelease();return true})()");
      browser("wait","--selector","body[data-fixture-late=done]");
      assert.equal(evaluate("location.pathname+location.search"),"/feed");
      assert.equal(rows(),20);
      assert.equal(evaluate("document.querySelectorAll('nav [role=group] button[aria-pressed=true]').length"),1);
    } finally {
      evaluate("(()=>{window.__fixtureRelease?.();window.fetch=window.__fixtureFetch;return true})()");
    }
  });
  await test("an emptied refresh window keeps older results behind Load more",()=>{
    go("/feed");waitRows();
    evaluate(`(async()=>{
      const first=await (await fetch('/api/articles?area=news')).json();
      window.__fixtureBoundary=first.items.at(-1).id;
      const older=await (await fetch('/api/articles?area=news&cursor='+encodeURIComponent(first.next_cursor))).json();
      window.__fixtureFetch=window.fetch;
      window.__fixtureRefreshes=0;
      window.fetch=(...args)=>{
        if(String(args[0])!=='/api/articles?area=news')return window.__fixtureFetch(...args);
        document.body.dataset.fixtureRefreshes=String(++window.__fixtureRefreshes);
        return Promise.resolve(Response.json(older));
      };
      window.__fixtureClock=Date.now;
      Date.now=()=>window.__fixtureClock()+61000;
      document.dispatchEvent(new Event('visibilitychange'));
      return true;
    })()`);
    try {
      browser("wait","--selector",".feed-update button");
      browser("click","--selector",".feed-update button");
      assert.equal(rows(),0);
      browser("wait","--selector",".feed-pagination button");
      // A second empty refresh still uses the original loaded boundary.
      evaluate("(()=>{Date.now=()=>window.__fixtureClock()+122000;document.dispatchEvent(new Event('visibilitychange'));return true})()");
      browser("wait","--selector","body[data-fixture-refreshes='2']");
      assert.equal(rows(),0);
      evaluate("(()=>{window.fetch=window.__fixtureFetch;Date.now=window.__fixtureClock;return true})()");
      browser("click","--selector",".feed-pagination button");waitRows();
      assert.equal(evaluate("[...document.querySelectorAll('.article-row')].every(e=>Number(e.id.slice(8))<window.__fixtureBoundary)"),true);
    } finally {
      evaluate("(()=>{window.fetch=window.__fixtureFetch;Date.now=window.__fixtureClock;return true})()");
    }
  });
  await test("a new synthetic publication is staged then reader-applied with an anchored window",async()=>{
    go("/feed");waitRows();
    browser("click","--selector",".feed-pagination button");
    browser("wait","--selector",".article-row:nth-child(21)");
    const before=rows();
    const response=await fetch(new URL("/__fixture/publish",fixture),{method:"POST"});
    assert.equal(response.status,204);
    // Deterministic elapsed-time trigger; not a wall-clock/timer benchmark.
    evaluate("(()=>{window.__fixtureClock=Date.now;Date.now=()=>window.__fixtureClock()+61000;document.dispatchEvent(new Event('visibilitychange'));return true})()");
    browser("wait","--selector",".feed-update button");
    assert.equal(rows(),before);
    evaluate("(()=>{const e=[...document.querySelectorAll('.article-row')].find(e=>e.getBoundingClientRect().bottom>0);window.__fixtureAnchor={id:e.id,top:e.getBoundingClientRect().top};return true})()");
    browser("click","--selector",".feed-update button");
    assert.equal(rows(),before+1);
    const displacement=evaluate("document.getElementById(window.__fixtureAnchor.id).getBoundingClientRect().top-window.__fixtureAnchor.top");
    assert.ok(typeof displacement === "number");
    assert.ok(Math.abs(displacement)<=1);
    evaluate("(()=>{Date.now=window.__fixtureClock;return true})()");
  });
} finally {
  close();
}
