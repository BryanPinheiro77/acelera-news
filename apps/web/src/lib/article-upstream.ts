import { parseArticlePage } from "./article-contract.ts";

const headers = { "Cache-Control": "no-store" };
const MAX_RESPONSE_BYTES = 1024 * 1024;

async function boundedJSON(response: Response): Promise<unknown> {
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
      if (size > MAX_RESPONSE_BYTES) throw new Error("Upstream response too large");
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
export async function forwardArticles(request: Request, origin: string): Promise<Response> {
  try {
    const base = new URL(origin);
    if (!["http:", "https:"].includes(base.protocol) || base.username || base.password || base.pathname !== "/" || base.search || base.hash) {
      throw new Error("Invalid API origin");
    }
    const target = new URL("/v1/articles", base);
    const input = new URL(request.url).searchParams;
    for (const key of ["limit", "before"]) {
      if (input.has(key)) target.searchParams.set(key, input.get(key)!);
    }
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
      await response.body?.cancel();
      throw new Error("Articles unavailable");
    }
    return Response.json(parseArticlePage(await boundedJSON(response)), { headers });
  } catch {
    return Response.json({ error: "articles_unavailable" }, { status: 503, headers });
  }
}
