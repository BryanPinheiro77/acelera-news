import { parseReading } from "./reading-contract.ts";
import { parseArticlePage } from "./article-contract.ts";
import type { Locale } from "./i18n/locales.ts";

const headers = { "Cache-Control": "no-store" };
const MAX_RESPONSE_BYTES = 1024 * 1024;
// Allow for a second title and summary on each of the 50 bounded feed items.
const MAX_LOCALIZED_FEED_BYTES = MAX_RESPONSE_BYTES + 512 * 1024;

async function upstreamUnavailable(response: Response, error: string): Promise<Response> {
  await response.body?.cancel();
  const retryAfter = response.status === 503 ? response.headers.get("retry-after") : null;
  // Forward only the short numeric delay from Go, never its error body.
  const responseHeaders = retryAfter && /^(?:[1-9]|[1-5]\d|60)$/.test(retryAfter)
    ? { ...headers, "Retry-After": retryAfter }
    : headers;
  return Response.json({ error }, { status: 503, headers: responseHeaders });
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
    for (const key of ["limit", "before", "area", "topic", "cursor"]) {
      for (const value of input.getAll(key)) target.searchParams.append(key, value);
    }
    if (locale) target.searchParams.set("language", locale);
    const response = await fetch(target, {
      cache: "no-store",
      redirect: "error",
      headers: { Accept: "application/json" },
      signal: AbortSignal.any([request.signal, AbortSignal.timeout(5000)]),
    });
    if (response.status === 400) {
      await response.body?.cancel();
      return Response.json({ error: "invalid_query" }, { status: 400, headers });
    }
    if (!response.ok) {
      return await upstreamUnavailable(response, "articles_unavailable");
    }
    const discovery = ["area", "topic", "cursor"].some((key) => input.has(key));
    const maxBytes = locale ? MAX_LOCALIZED_FEED_BYTES : MAX_RESPONSE_BYTES;
    const page = parseArticlePage(await boundedJSON(response, maxBytes), discovery, locale);
    return Response.json(page, { headers });
  } catch {
    return Response.json({ error: "articles_unavailable" }, { status: 503, headers });
  }
}

// Fixed ID route and explicit reading fields only. No reader cookies/headers
// are forwarded to Go; the validated interface locale is passed by the caller.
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
    const response = await fetch(target, { cache: "no-store", redirect: "error", headers: { Accept: "application/json" }, signal: AbortSignal.any([request.signal, AbortSignal.timeout(5000)]) });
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
