import { parseReading } from "./reading-contract.ts";
import { parseArticlePage } from "./article-contract.ts";
import { plainMath } from "./tex.ts";
import type { Locale } from "./i18n/locales.ts";

const headers = { "Cache-Control": "no-store" };
const MAX_RESPONSE_BYTES = 1024 * 1024;
// Allow for a second title and summary on each of the 50 bounded feed items.
const MAX_LOCALIZED_FEED_BYTES = MAX_RESPONSE_BYTES + 512 * 1024;

async function upstreamUnavailable(response: Response, error: string): Promise<Response> {
  await response.body?.cancel();
  const limited = response.status === 429;
  const retryAfter = response.status === 503 || limited ? response.headers.get("retry-after") : null;
  // Forward only the short numeric delay from Go, never its error body.
  const responseHeaders = retryAfter && /^(?:[1-9]|[1-5]\d|60)$/.test(retryAfter)
    ? { ...headers, "Retry-After": retryAfter }
    : headers;
  return Response.json({ error: limited ? "rate_limited" : error }, { status: limited ? 429 : 503, headers: responseHeaders });
}

// The reader's address for Go's per-client limit (issue #56). Caddy, the only
// published entry point, replaces X-Forwarded-For with the peer address; the
// last entry is the one it added. Anything that is not a plain IP is dropped.
export function clientAddress(request: { headers: Pick<Headers, "get"> }): string | null {
  const forwarded = request.headers.get("x-forwarded-for");
  const last = forwarded?.split(",").at(-1)?.trim() ?? "";
  if (last.length < 2 || last.length > 45) return null;
  if (/^\d{1,3}(?:\.\d{1,3}){3}$/.test(last) || (/^[0-9a-fA-F:.]+$/.test(last) && last.includes(":"))) return last;
  return null;
}

function upstreamHeaders(request: { headers: Pick<Headers, "get"> }): HeadersInit {
  const client = clientAddress(request);
  return client ? { Accept: "application/json", "X-Acelera-Client": client } : { Accept: "application/json" };
}

async function boundedJSON(response: Response, maxBytes = MAX_RESPONSE_BYTES): Promise<unknown> {
  if (!response.headers.get("content-type")?.includes("application/json") || !response.body) {
    throw new Error("Invalid upstream response");
  }
  const reader = response.body.getReader();
  const chunks: Uint8Array[] = [];
  let size = 0;
  try {
    while (true) {
      const { done, value } = await reader.read();
      if (done) break;
      size += value.byteLength;
      if (size > maxBytes) throw new Error("Upstream response too large");
      chunks.push(value);
    }
    const bytes = new Uint8Array(size);
    let offset = 0;
    for (const chunk of chunks) { bytes.set(chunk, offset); offset += chunk.byteLength; }
    return JSON.parse(new TextDecoder("utf-8", { fatal: true }).decode(bytes));
  } finally {
    await reader.cancel().catch(() => {});
    reader.releaseLock();
  }
}

// Presentation-only forwarding: Go remains responsible for query/publication rules.
export async function forwardArticles(request: Request, origin: string, locale?: Locale): Promise<Response> {
  try {
    const base = new URL(origin);
    if (!["http:", "https:"].includes(base.protocol) || base.username || base.password || base.pathname !== "/" || base.search || base.hash) {
      throw new Error("Invalid API origin");
    }
    const target = new URL("/v1/articles", base);
    const input = new URL(request.url).searchParams;
    for (const key of ["limit", "before", "area", "topic", "cursor", "q", "order"]) {
      for (const value of input.getAll(key)) target.searchParams.append(key, value);
    }
    if (locale) target.searchParams.set("language", locale);
    const response = await fetch(target, {
      cache: "no-store",
      redirect: "error",
      headers: upstreamHeaders(request),
      signal: AbortSignal.any([request.signal, AbortSignal.timeout(5000)]),
    });
    if (response.status === 400) {
      await response.body?.cancel();
      return Response.json({ error: "invalid_query" }, { status: 400, headers });
    }
    if (!response.ok) {
      return await upstreamUnavailable(response, "articles_unavailable");
    }
    const discovery = ["area", "topic", "cursor", "order"].some((key) => input.has(key));
    const maxBytes = locale ? MAX_LOCALIZED_FEED_BYTES : MAX_RESPONSE_BYTES;
    const page = parseArticlePage(await boundedJSON(response, maxBytes), discovery, locale);
    return Response.json(page, { headers });
  } catch {
    return Response.json({ error: "articles_unavailable" }, { status: 503, headers });
  }
}

// Fixed ID route and explicit reading fields only. No reader cookies or other
// headers reach Go, only the validated client address and interface locale.
export async function forwardReading(request: Request, origin: string, id: string, locale: string): Promise<Response> {
  try {
    if (!/^[1-9]\d{0,15}$/.test(id) || !Number.isSafeInteger(Number(id))) return Response.json({ error: "invalid_id" }, { status: 400, headers });
    const base = new URL(origin);
    if (!["http:", "https:"].includes(base.protocol) || base.username || base.password || base.pathname !== "/" || base.search || base.hash) throw new Error("Invalid API origin");
    const query = new URL(request.url).searchParams;
    if (query.getAll("choice").length > 1) return Response.json({ error: "invalid_query" }, { status: 400, headers });
    const target = new URL(`/v1/articles/${id}/reading`, base);
    target.searchParams.set("language", locale);
    if (query.has("choice")) target.searchParams.set("choice", query.get("choice")!);
    const response = await fetch(target, { cache: "no-store", redirect: "error", headers: upstreamHeaders(request), signal: AbortSignal.any([request.signal, AbortSignal.timeout(5000)]) });
    if (response.status === 400 || response.status === 404) {
      await response.body?.cancel();
      return Response.json({ error: response.status === 404 ? "not_found" : "invalid_preference" }, { status: response.status, headers });
    }
    if (!response.ok) return await upstreamUnavailable(response, "reading_unavailable");
    const document = parseReading(await boundedJSON(response));
    if (document.id !== Number(id)) throw new Error("Reading identity mismatch");
    return Response.json(document, { headers });
  } catch {
    return Response.json({ error: "reading_unavailable" }, { status: 503, headers });
  }
}

/** A publication's own title and description for its page metadata. */
export type ReadingMetadata = { title: string; description: string };

// maxDescription keeps a description within what search and sharing previews show.
const maxDescription = 160;

function describe(text: string): string {
  const flat = text.replace(/\s+/g, " ").trim();
  if (flat.length <= maxDescription) return flat;
  const cut = flat.slice(0, maxDescription - 1);
  const space = cut.lastIndexOf(" ");
  return `${(space > maxDescription / 2 ? cut.slice(0, space) : cut).replace(/[\s.,;:]+$/, "")}…`;
}

/**
 * The title and description a reading page shows to tabs, search and link
 * previews: the displayed title, else the admitted original title, and the
 * summary or abstract, else the AI text's first paragraph. Go applies the
 * same publication visibility as the page; any failure returns null so the
 * page keeps its generic metadata.
 */
export async function readingMetadata(origin: string, id: string, locale: string, request: { headers: Pick<Headers, "get"> }): Promise<ReadingMetadata | null> {
  try {
    if (!/^[1-9]\d{0,15}$/.test(id) || !Number.isSafeInteger(Number(id))) return null;
    const base = new URL(origin);
    if (!["http:", "https:"].includes(base.protocol) || base.username || base.password || base.pathname !== "/" || base.search || base.hash) return null;
    const target = new URL(`/v1/articles/${id}/reading`, base);
    target.searchParams.set("language", locale);
    const response = await fetch(target, { cache: "no-store", redirect: "error", headers: upstreamHeaders(request), signal: AbortSignal.timeout(3000) });
    if (!response.ok) { await response.body?.cancel(); return null; }
    const document = parseReading(await boundedJSON(response));
    if (document.id !== Number(id)) return null;
    const title = plainMath(document.content?.title || document.original_title).trim();
    if (!title) return null;
    const summary = document.research?.abstract || document.content?.summary || document.body?.paragraphs[0] || "";
    return { title, description: describe(plainMath(summary)) };
  } catch {
    return null;
  }
}
