const headers = { "Cache-Control": "no-store", "Referrer-Policy": "no-referrer" };
const actions = new Set(["subscribe", "confirm", "unsubscribe"]);

// Fixed paths, bounded bodies and controlled responses: no token, mailbox or
// provider error is reflected to the browser or placed in an upstream URL.
export async function forwardNewsletter(request: Request, action: string, apiOrigin: string, siteURL: string): Promise<Response> {
  // Browsers send the bare origin; SITE_URL may carry a trailing slash or path.
  const siteOrigin = URL.canParse(siteURL) ? new URL(siteURL).origin : siteURL;
  const status = action === "status" && request.method === "GET";
  if (!status && (!actions.has(action) || request.method !== "POST")) return Response.json({ error: "invalid_request" }, { status: 400, headers });
  if (!status && request.headers.get("origin") !== siteOrigin) return Response.json({ error: "invalid_origin" }, { status: 403, headers });
  try {
    let body: Uint8Array<ArrayBuffer> | undefined;
    if (!status) {
      if (request.headers.get("content-type")?.split(";")[0].trim() !== "application/json" || !request.body) throw new Error("Invalid request");
      const reader = request.body.getReader();
      const chunks: Uint8Array[] = [];
      let size = 0;
      try {
        while (true) {
          const { done, value } = await reader.read();
          if (done) break;
          size += value.byteLength;
          if (size > 2048) throw new Error("Request too large");
          chunks.push(value);
        }
      } finally { await reader.cancel().catch(() => {}); reader.releaseLock(); }
      body = new Uint8Array(size);
      let offset = 0;
      for (const chunk of chunks) { body.set(chunk, offset); offset += chunk.byteLength; }
    }
    const upstream = await fetch(new URL(`/v1/newsletter/${action}`, apiOrigin), {
      method: status ? "GET" : "POST", headers: { "Content-Type": "application/json", Origin: siteOrigin },
      body, cache: "no-store", redirect: "error", signal: AbortSignal.any([request.signal, AbortSignal.timeout(8000)]),
    });
    if (status) {
      const text = await boundedResponse(upstream);
      const parsed: unknown = JSON.parse(text);
      const enabled = upstream.ok && typeof parsed === "object" && parsed !== null && "enabled" in parsed && parsed.enabled === true;
      return Response.json({ enabled }, { headers });
    }
    await upstream.body?.cancel();
    if (upstream.status === 202) return Response.json({ status: "accepted" }, { status: 202, headers });
    const code = upstream.status === 400 ? 400 : upstream.status === 429 ? 429 : 503;
    return Response.json({ error: code === 400 ? "invalid_request" : code === 429 ? "rate_limited" : "unavailable" }, { status: code, headers });
  } catch {
    return status ? Response.json({ enabled: false }, { headers }) : Response.json({ error: "unavailable" }, { status: 503, headers });
  }
}

async function boundedResponse(response: Response): Promise<string> {
  if (!response.body) throw new Error("Empty response");
  const reader = response.body.getReader();
  let result = "";
  const decoder = new TextDecoder("utf-8", { fatal: true });
  let size = 0;
  try {
    while (true) {
      const { done, value } = await reader.read();
      if (done) break;
      size += value.byteLength;
      if (size > 1024) throw new Error("Response too large");
      result += decoder.decode(value, { stream: true });
    }
    return result + decoder.decode();
  } finally { await reader.cancel().catch(() => {}); reader.releaseLock(); }
}
