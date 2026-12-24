import assert from "node:assert/strict";
import { test } from "node:test";
import { parseReading, relatedSelection } from "../src/lib/reading-contract.ts";
import { forwardReading, readingMetadata } from "../src/lib/article-upstream.ts";

const original = {
  id: 1, source_name: "Synthetic test source", original_url: "https://example.invalid/source",
  original_title: "Synthetic original", original_language: "en", author: "", published_at: null, source_updated_at: null,
  content_version: 1, scope: "title_summary", status: "original", reason: "same_language",
  target_language: "en", display_language: "en", original_available: true, translation_kind: "",
  content: { title: "Synthetic original", summary: "Synthetic summary" },
};

test("reading parser separates ready bodies, non-ready states and translation attribution", () => {
  assert.deepEqual(parseReading({ ...original, private_field: "hidden" }), original);
  for (const status of ["queued", "pending", "failed", "unavailable"]) {
    const state = { ...original, status, display_language: "", content: null };
    assert.equal(parseReading(state).content, null);
    assert.equal(parseReading(state).original_title, original.original_title);
    assert.throws(() => parseReading({ ...state, content: original.content }));
    assert.throws(() => parseReading({ ...state, display_language: "en" }));
  }
  assert.throws(() => parseReading({ ...original, status: "unavailable", original_available: false, content: null, display_language: "" }));
  assert.equal(parseReading({ ...original, status: "unavailable", original_available: false, original_title: "", content: null, display_language: "" }).original_title, "");
  assert.throws(() => parseReading({ ...original, status: "translated" }));
  assert.equal(parseReading({ ...original, status: "translated", translation_kind: "machine" }).translation_kind, "machine");
  for (const patch of [{ original_url: "javascript:alert(1)" }, { original_url: "https://user:secret@example.invalid" }, { published_at: "nope" }, { scope: "full_text" }, { id: 0 }, { original_available: false }, { content: null }]) {
    assert.throws(() => parseReading({ ...original, ...patch }));
  }
});

test("original research abstracts are bounded, separately labeled and never substituted into translations", async () => {
  const research = {
    id: "2612.00001", version: 2, abstract: "Fictional original abstract. ".repeat(100),
    authors: [], creator: "Synthetic author, supplied verbatim", categories: ["cs.CR", "cs.DB"],
    license_url: "https://creativecommons.org/licenses/by/4.0/", announced_at: "2026-12-12T00:00:00Z", review_status: "unknown",
  };
  const abstractOriginal = { ...original, scope: "research_abstract", content: { title: original.original_title, summary: "" } };
  const parsed = parseReading({ ...abstractOriginal, research: { ...research, private_field: "discard" } });
  assert.deepEqual(parsed.research, research);
  assert.ok(parsed.content);
  assert.equal(parsed.content.summary, "");
  for (const patch of [{ abstract: "x".repeat(32001) }, { abstract: "" }, { review_status: "peer_reviewed" }, { version: 0 }, { license_url: "javascript:alert(1)" }, { authors: [1] }, { categories: [] }, { announced_at: "invalid" }]) {
    assert.throws(() => parseReading({ ...abstractOriginal, research: { ...research, ...patch } }));
  }
  assert.throws(() => parseReading({ ...abstractOriginal, scope: "title_summary", research, status: "translated", translation_kind: "machine" }));
  assert.throws(() => parseReading({ ...abstractOriginal, research, status: "unavailable", content: null, display_language: "" }));
  const saved = globalThis.fetch;
  try {
    globalThis.fetch = async () => Response.json({ ...abstractOriginal, research });
    const response = await forwardReading(new Request("http://localhost/api/articles/1/reading?choice=original"), "http://127.0.0.1:8080", "1", "en");
    assert.equal(response.status, 200);
    assert.deepEqual((await response.json()).research, research);
  } finally { globalThis.fetch = saved; }
});

test("reading proxy forwards only ID, explicit choice and the server locale", async () => {
  const saved = globalThis.fetch;
  try {
    globalThis.fetch = async (url, options) => {
      assert.equal(String(url), "http://127.0.0.1:8080/v1/articles/1/reading?language=es&choice=original");
      assert.equal(new Headers(options?.headers).get("Cookie"), null);
      assert.equal(new Headers(options?.headers).get("Authorization"), null);
      assert.equal(options?.redirect, "error");
      return Response.json({ ...original, private_field: "hidden" });
    };
    const response = await forwardReading(new Request("http://localhost/api/articles/1/reading?choice=original&language=en&scope=full_text", { headers: { Cookie: "private", Authorization: "private" } }), "http://127.0.0.1:8080", "1", "es");
    assert.equal(response.status, 200);
    assert.equal(response.headers.get("cache-control"), "no-store");
    assert.deepEqual(await response.json(), original);
    for (const status of [400, 404, 500]) {
      globalThis.fetch = async () => new Response("secret upstream detail", { status });
      const r = await forwardReading(new Request("http://localhost/api/articles/1/reading"), "http://127.0.0.1:8080", "1", "en");
      assert.equal(r.status, status === 500 ? 503 : status);
      assert.equal((await r.text()).includes("secret"), false);
    }
    globalThis.fetch = async () => Response.json({ ...original, id: 2 });
    assert.equal((await forwardReading(new Request("http://localhost/api/articles/1/reading"), "http://127.0.0.1:8080", "1", "en")).status, 503);
    globalThis.fetch = async () => { assert.fail("invalid path/query must not reach Go"); };
    for (const [id, query] of [["../1", ""], ["1", "?choice=en&choice=es"]]) {
      assert.equal((await forwardReading(new Request(`http://localhost/api/articles/1/reading${query}`), "http://127.0.0.1:8080", id, "en")).status, 400);
    }
  } finally { globalThis.fetch = saved; }
});

test("abstract translation has its own scope, complete body and original title", () => {
  const research = {
    id: "2612.00001", version: 2, abstract: "Abstract científico fictício. ".repeat(80),
    authors: ["Synthetic Author"], creator: "", categories: ["cs.AI"], license_url: "", announced_at: null, review_status: "unknown",
  };
  const document = { ...original, scope: "research_abstract", status: "translated", translation_kind: "machine", display_language: "pt-BR", content: { title: original.original_title, summary: "" }, research };
  const parsed = parseReading(document);
  assert.equal(parsed.scope, "research_abstract");
  assert.equal(parsed.research?.abstract, research.abstract);
  for (const patch of [
    { scope: "title_summary" }, { research: undefined },
    { content: { title: "Wrong translated card title", summary: "Card excerpt" } },
    { translation_kind: "" }, { status: "pending", content: null, display_language: "", translation_kind: "" },
  ]) assert.throws(() => parseReading({ ...document, ...patch }));
  for (const status of ["queued", "pending", "failed", "unavailable"]) {
    assert.equal(parseReading({ ...document, status, research: undefined, content: null, display_language: "", translation_kind: "" }).status, status);
  }
});

test("advisory records need real calendar days and the CVE's NVD link", () => {
  const advisory = { cve_id: "CVE-2026-0001", vendor: "Vendor", product: "Product", name: "Name", date_added: "2026-12-01",
    description: "Synthetic full description.", forensic_triage: "", required_action: "Apply updates.", due_date: "2026-12-22",
    ransomware_use: "Unknown", notes: "", cwes: ["CWE-79"], nvd_url: "https://nvd.nist.gov/vuln/detail/CVE-2026-0001" };
  assert.equal(parseReading({ ...original, advisory }).advisory?.description, "Synthetic full description.");
  for (const date of ["2026-99-99", "2026-02-31", "2026-13-01", "2026-1-1", "2026-12-01T00:00:00Z"]) {
    assert.throws(() => parseReading({ ...original, advisory: { ...advisory, date_added: date } }), /Invalid advisory/);
    assert.throws(() => parseReading({ ...original, advisory: { ...advisory, due_date: date } }), /Invalid advisory/);
  }
  assert.throws(() => parseReading({ ...original, advisory: { ...advisory, nvd_url: "https://example.invalid/CVE-2026-0001" } }));
  assert.throws(() => parseReading({ ...original, advisory: { ...advisory, description: 7 } }));
});

test("AI-written bodies are bounded, credited and dropped back to the summary when malformed", () => {
  const body = {
    language: "en", paragraphs: [" Fictional one. ", "Fictional two.", "Fictional three."],
    sources: [{ url: "https://example.invalid/source", name: "Synthetic test source", role: "original" },
      { url: "https://registry.invalid/report", name: "registry.invalid", role: "corroborating", private_field: "x" }],
  };
  const parsed = parseReading({ ...original, body });
  assert.deepEqual(parsed.body, {
    kind: "news", language: "en", paragraphs: ["Fictional one.", "Fictional two.", "Fictional three."],
    sources: [{ url: "https://example.invalid/source", name: "Synthetic test source", role: "original" },
      { url: "https://registry.invalid/report", name: "registry.invalid", role: "corroborating" }],
  });
  const long = "é".repeat(1500);
  for (const patch of [
    { language: "pt-BR" }, // Not the displayed language.
    { language: "fr" },
    { paragraphs: ["a", "b"] },
    { paragraphs: [long + "x", "b", "c"] },
    { paragraphs: [long, long, long, long, "x"] }, // Over 6,000 characters in total.
    { paragraphs: ["a", " ", "c"] },
    { sources: [] },
    { sources: [{ url: "javascript:alert(1)", name: "x", role: "original" }] },
    { sources: [{ url: "http://example.invalid/x", name: "x", role: "original" }] },
    { sources: [{ url: "https://example.invalid/x", name: "x", role: "author" }] },
    { kind: "opinion" },
    { sections: [1, 2, 3] }, // A news retelling has no parts.
  ]) {
    const reading = parseReading({ ...original, body: { ...body, ...patch } });
    assert.equal(reading.body, undefined, JSON.stringify(patch).slice(0, 80));
    assert.equal(reading.content?.summary, original.content.summary);
  }
  assert.equal(parseReading({ ...original, body: { ...body, paragraphs: [long, long, long, long] } }).body?.paragraphs.length, 4);
  // Before the title/summary translation is ready, a body reads in the target
  // language only, and only while the original is admitted.
  const queued = { ...original, status: "queued", display_language: "", content: null, target_language: "pt-BR" };
  assert.equal(parseReading({ ...queued, body: { ...body, language: "pt-BR" } }).body?.language, "pt-BR");
  assert.equal(parseReading({ ...queued, body }).body, undefined);
  assert.equal(parseReading({ ...queued, original_available: false, original_title: "", body: { ...body, language: "pt-BR" } }).body, undefined);
});

test("explanations of papers and advisories keep their four parts in order (ADR 0064)", () => {
  const explanation = {
    kind: "paper", language: "en", paragraphs: ["What.", "Details.", "More details.", "Impact.", "Closing."], sections: [1, 2, 2, 3, 4],
    sources: [{ url: "https://arxiv.org/abs/2612.00001", name: "arXiv", role: "record" }, { url: "https://arxiv.org/html/2612.00001v1", name: "arXiv", role: "paper" }],
  };
  assert.deepEqual(parseReading({ ...original, body: explanation }).body?.sections, [1, 2, 2, 3, 4]);
  assert.equal(parseReading({ ...original, body: { ...explanation, kind: "advisory" } }).body?.kind, "advisory");
  for (const sections of [undefined, [1, 2, 3, 4], [1, 3, 2, 3, 4], [2, 2, 3, 4, 4], [1, 2, 3, 3, 3], [1, 2, 2, 3, 5], [1, 2, 2.5, 3, 4]]) {
    assert.equal(parseReading({ ...original, body: { ...explanation, sections } }).body, undefined, JSON.stringify(sections));
  }
  // At most two paragraphs per part.
  const six = { ...explanation, paragraphs: [...explanation.paragraphs, "Extra."] };
  assert.equal(parseReading({ ...original, body: { ...six, sections: [1, 1, 2, 2, 3, 4] } }).body?.paragraphs.length, 6);
  assert.equal(parseReading({ ...original, body: { ...six, sections: [1, 1, 1, 2, 3, 4] } }).body, undefined);
});

test("reading metadata names the publication and keeps the reader's client address", async (t) => {
  const seen: { url: string; client: string | null }[] = [];
  const reply = (body: unknown, status = 200) => async (url: Parameters<typeof globalThis.fetch>[0], init?: RequestInit) => {
    seen.push({ url: String(url), client: new Headers(init?.headers).get("X-Acelera-Client") });
    return Response.json(body, { status });
  };
  const request = { headers: new Headers({ "x-forwarded-for": "203.0.113.7" }) };
  const long = "Palavra ".repeat(60);
  const fetch = t.mock.method(globalThis, "fetch", reply({ ...original, content: { title: "Título $O(n)$ sintético", summary: long } }));
  const own = await readingMetadata("http://api.invalid/", "1", "pt-BR", request);
  assert.equal(own?.title, "Título O(n) sintético");
  assert.ok(own!.description.length <= 160 && own!.description.endsWith("…"));
  assert.equal(seen[0].url, "http://api.invalid/v1/articles/1/reading?language=pt-BR");
  assert.equal(seen[0].client, "203.0.113.7");
  // A pending translation keeps the admitted original title.
  fetch.mock.mockImplementation(reply({ ...original, status: "queued", display_language: "", content: null }));
  assert.deepEqual(await readingMetadata("http://api.invalid/", "1", "pt-BR", request), { title: "Synthetic original", description: "" });
  // Withdrawn, failing, mismatched or invalid requests keep the generic metadata.
  fetch.mock.mockImplementation(reply({ error: "not_found" }, 404));
  assert.equal(await readingMetadata("http://api.invalid/", "1", "pt-BR", request), null);
  fetch.mock.mockImplementation(reply({ ...original, id: 2 }));
  assert.equal(await readingMetadata("http://api.invalid/", "1", "pt-BR", request), null);
  const calls = fetch.mock.callCount();
  assert.equal(await readingMetadata("http://api.invalid/", "0", "pt-BR", request), null);
  assert.equal(await readingMetadata("http://user:pw@api.invalid/", "1", "pt-BR", request), null);
  assert.equal(fetch.mock.callCount(), calls);
});

test("a pending body notice is kept only without a body", () => {
  const base = { id: 1, source_name: "Synthetic", original_url: "https://example.invalid/a", original_language: "en", original_title: "T", author: "",
    published_at: null, source_updated_at: null, content_version: 1, scope: "title_summary", status: "original", reason: "", target_language: "",
    display_language: "en", original_available: true, translation_kind: "", content: { title: "T", summary: "S" } };
  assert.equal(parseReading({ ...base, body_pending: "news" }).body_pending, "news");
  assert.equal(parseReading({ ...base, body_pending: "paper" }).body_pending, "paper");
  assert.equal(parseReading({ ...base, body_pending: true }).body_pending, undefined);
  const body = { kind: "news", language: "en", paragraphs: ["One.", "Two.", "Three."], sources: [{ url: "https://example.invalid/a", name: "Synthetic", role: "original" }] };
  const withBody = parseReading({ ...base, body, body_pending: "news" });
  assert.ok(withBody.body);
  assert.equal(withBody.body_pending, undefined);
});

test("the reader keeps grouped reports of the same story", () => {
  const base = { id: 1, source_name: "Synthetic", original_url: "https://example.invalid/a", original_language: "en", original_title: "T", author: "",
    published_at: null, source_updated_at: null, content_version: 1, scope: "title_summary", status: "original", reason: "", target_language: "",
    display_language: "en", original_available: true, translation_kind: "", content: { title: "T", summary: "S" } };
  const report = { id: 2, source_name: "Synthetic B" };
  assert.deepEqual(parseReading({ ...base, also_in: [report, { id: 3.5, source_name: "C" }] }).also_in, [report]);
  assert.equal(parseReading(base).also_in, undefined);
});

test("related publications follow the reading's area and known topics", () => {
  assert.deepEqual(relatedSelection("news", ["security", "ai", "ai", "unknown-topic"]), { area: "news", topics: ["ai", "security"] });
  assert.deepEqual(relatedSelection("security-advisory", ["security"]), { area: "news", topics: ["security"] });
  assert.deepEqual(relatedSelection("paper", ["science"]), { area: "papers", topics: ["science"] });
  assert.equal(relatedSelection("unknown", ["ai"]), undefined);
  assert.equal(relatedSelection("news", []), undefined);
  assert.equal(relatedSelection("news", "ai"), undefined);
  assert.equal(relatedSelection(undefined, undefined), undefined);
  // The proxy and the browser both parse the reading: the projection keeps it.
  const base = { id: 1, source_name: "Synthetic", original_url: "https://example.invalid/a", original_language: "en", original_title: "T", author: "",
    published_at: null, source_updated_at: null, content_version: 1, scope: "title_summary", status: "original", reason: "", target_language: "",
    display_language: "en", original_available: true, translation_kind: "", content: { title: "T", summary: "S" } };
  const once = parseReading({ ...base, content_type: "news", topics: ["web", "ai", "x"] });
  assert.deepEqual([once.content_type, once.topics], ["news", ["ai", "web"]]);
  assert.deepEqual(parseReading(JSON.parse(JSON.stringify(once))).topics, ["ai", "web"]);
  assert.equal(parseReading({ ...base, content_type: "unknown", topics: ["ai"] }).topics, undefined);
});
