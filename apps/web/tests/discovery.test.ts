import assert from "node:assert/strict";
import { test } from "node:test";
import { type DiscoverySelection, articleURL, discoveryHref, routeSelection } from "../src/lib/discovery.ts";
import { parseArticlePage } from "../src/lib/article-contract.ts";
import { forwardArticles } from "../src/lib/article-upstream.ts";
import { fetchArticleWindow } from "../src/lib/feed-refresh.ts";

const selection: DiscoverySelection = { area: "papers", topics: ["ai", "security"] };
const item = (id: number) => ({ id, title: "Synthetic discovery transport fixture", summary: "Not real content", original_url: `https://publisher.invalid/${id}`, original_language: "en", source_name: "Synthetic publisher", published_at: null, source_updated_at: null, content_type: "paper", topics: ["ai"], cursor_after: `token_${id}` });

test("routes preserve area/topics using canonical IDs and reject invalid URL selections", () => {
  assert.equal(discoveryHref("papers",[]), "/papers");
  assert.equal(discoveryHref("news",["ai"]), "/topics/ai");
  assert.equal(discoveryHref("papers",["security"]), "/topics/security?area=papers");
  assert.equal(discoveryHref("news",["security","ai","ai"]), "/feed?topic=ai&topic=security");
  assert.deepEqual(routeSelection("news",{area:"papers"},"security"), {area:"papers",topics:["security"]});
  assert.equal(routeSelection("news",{topic:"Segurança"}),null);
  assert.equal(routeSelection("news",{area:["news","papers"]},"ai"),null);
  assert.equal(routeSelection("news",{topic:Array(7).fill("ai")}),null);
  assert.equal(routeSelection("news",{area:"papers"}),null);
  assert.equal(articleURL(selection,"opaque_token"), "/api/articles?area=papers&topic=ai&topic=security&order=date&cursor=opaque_token");
});

test("discovery transport requires classification and Go-issued continuation fields", () => {
  const page = {items:[item(3)],next_before:null,next_cursor:"token_3"};
  assert.deepEqual(parseArticlePage(page,true),page);
  for (const patch of [{content_type:"invented"},{topics:["ai","ai"]},{topics:["translated-label"]},{cursor_after:""}]) {
    assert.throws(()=>parseArticlePage({...page,items:[{...item(3),...patch}]},true));
  }
  assert.throws(()=>parseArticlePage({...page,next_cursor:"wrong_boundary"},true));
  assert.throws(()=>parseArticlePage({items:[item(3)],next_before:null},true));
});

test("proxy preserves repeated topic/scalar inputs for Go validation without forwarding cookies", async(t)=>{
  const calls: string[]=[];
  t.mock.method(globalThis,"fetch",async(url: Parameters<typeof fetch>[0],options?: RequestInit)=>{
    calls.push(String(url));
    assert.equal(new Headers(options?.headers).get("Cookie"),null);
    return Response.json({items:[item(3)],next_before:null,next_cursor:null});
  });
  const response=await forwardArticles(new Request("http://web.invalid/api/articles?area=papers&area=news&topic=ai&topic=security&cursor=token_4&private=ignored",{headers:{cookie:"private=value"}}),"http://127.0.0.1:8080");
  assert.equal(response.status,200);
  assert.deepEqual(calls,["http://127.0.0.1:8080/v1/articles?area=papers&area=news&topic=ai&topic=security&cursor=token_4"]);
});

test("filtered refresh retains selected query and a server token at the trimmed boundary",async(t)=>{
  const calls: string[]=[];
  t.mock.method(globalThis,"fetch",async(url: Parameters<typeof fetch>[0])=>{
    calls.push(String(url));
    return Response.json(calls.length===1 ? {items:[item(8),item(7)],next_before:null,next_cursor:"token_7"} : {items:[item(6),item(3)],next_before:null,next_cursor:null});
  });
  const result=await fetchArticleWindow({ id: 5 },new AbortController().signal,selection);
  assert.deepEqual(result.items.map(item=>item.id),[8,7,6]);
  assert.equal(result.next_cursor,"token_6");
  assert.deepEqual(calls,["/api/articles?area=papers&topic=ai&topic=security&order=date","/api/articles?area=papers&topic=ai&topic=security&order=date&cursor=token_7"]);
});

test("an emptied loaded window retains its previous bound cursor without loading older results",async(t)=>{
  t.mock.method(globalThis,"fetch",async()=>Response.json({items:[item(4),item(3)],next_before:null,next_cursor:null}));
  const result=await fetchArticleWindow({ id: 5 },new AbortController().signal,selection,"previous_boundary_5");
  assert.deepEqual(result.items,[]);
  assert.equal(result.next_cursor,"previous_boundary_5");
});

test("search text travels in the URL and the API request (issue #110)", () => {
  assert.deepEqual(routeSelection("news", { q: "  Kubernetes   sidecars " }), { area: "news", topics: [], query: "Kubernetes sidecars" });
  assert.deepEqual(routeSelection("news", { q: "" }), { area: "news", topics: [] });
  assert.equal(routeSelection("news", { q: ["a", "b"] }), null);
  assert.equal(routeSelection("news", { q: "x".repeat(101) }), null);
  assert.equal(discoveryHref("news", [], "vazamento de dados"), "/feed?q=vazamento+de+dados");
  assert.equal(discoveryHref("papers", ["ai"], "llm"), "/topics/ai?area=papers&q=llm");
  assert.equal(discoveryHref("news", ["ai", "security"], "breach"), "/feed?topic=ai&topic=security&q=breach");
  assert.equal(discoveryHref("news", ["ai"]), "/topics/ai");
  assert.equal(articleURL({ area: "news", topics: ["security"], query: "ransomware" }, "c1"), "/api/articles?area=news&topic=security&q=ransomware&order=date&cursor=c1");
});

test("the date order is requested explicitly and never mixed with ID positions (ADR 0063)", async(t)=>{
  const calls: string[]=[];
  const dated=(id: number, feed_at: string)=>({...item(id),feed_at});
  t.mock.method(globalThis,"fetch",async(url: Parameters<typeof fetch>[0])=>{
    calls.push(String(url));
    return Response.json({items:[dated(2,"2026-12-23T10:00:00Z"),dated(9,"2026-12-22T10:00:00Z")],next_before:null,next_cursor:null});
  });
  // The proxy forwards the opt-in and keeps feed_at for the browser.
  const response=await forwardArticles(new Request("http://web.invalid/api/articles?area=news&order=date"),"http://127.0.0.1:8080");
  assert.deepEqual(calls,["http://127.0.0.1:8080/v1/articles?area=news&order=date"]);
  const page=parseArticlePage(await response.json(),true);
  assert.deepEqual(page.items.map(entry=>[entry.id,entry.feed_at]),[[2,"2026-12-23T10:00:00Z"],[9,"2026-12-22T10:00:00Z"]]);
  // A boundary saved from the other order is refused, not compared by ID.
  await assert.rejects(fetchArticleWindow({id:5},new AbortController().signal,selection,"token_5"),/Feed order changed/);
  assert.throws(()=>parseArticlePage({items:[dated(9,"2026-12-23T10:00:00Z"),item(2)],next_before:null,next_cursor:null},true),/Feed order changed/);
});
