export type ReadingDocument = {
  id: number;
  source_name: string;
  original_url: string;
  original_language: string;
  original_title: string;
  author: string;
  published_at: string | null;
  source_updated_at: string | null;
  content_version: number;
  scope: "title_summary";
  status: "original" | "translated" | "pending" | "unavailable" | "failed";
  reason: string;
  target_language: string;
  display_language: string;
  original_available: boolean;
  translation_kind: "" | "machine" | "human";
  content: { title: string; summary: string } | null;
};

export function parseReading(value: unknown): ReadingDocument {
  if (!value || typeof value !== "object") throw new Error("Invalid reading response");
  const d = value as Record<string, unknown>;
  for (const key of ["source_name", "original_url", "original_language", "original_title", "author", "reason", "target_language", "display_language", "translation_kind"]) {
    if (typeof d[key] !== "string") throw new Error("Invalid reading metadata");
  }
  for (const key of ["id", "content_version"]) {
    if (!Number.isSafeInteger(d[key]) || (d[key] as number) < 1) throw new Error("Invalid reading identity");
  }
  for (const key of ["published_at", "source_updated_at"]) {
    if (d[key] !== null && (typeof d[key] !== "string" || !Number.isFinite(Date.parse(d[key])))) throw new Error("Invalid reading date");
  }
  const url = new URL(d.original_url as string);
  if (!["https:", "http:"].includes(url.protocol) || url.username || url.password) throw new Error("Invalid source URL");
  if (d.scope !== "title_summary" || typeof d.original_available !== "boolean" || !["original", "translated", "pending", "unavailable", "failed"].includes(d.status as string)) throw new Error("Invalid reading state");
  if (!d.original_available && d.original_title !== "") throw new Error("Unadmitted original title");
  const ready = d.status === "original" || d.status === "translated";
  if (ready) {
    if (!d.content || typeof d.content !== "object" || !d.display_language || !d.original_available) throw new Error("Missing reading text");
    const content = d.content as Record<string, unknown>;
    if (typeof content.title !== "string" || !content.title.trim() || typeof content.summary !== "string") throw new Error("Invalid reading text");
    if (d.status === "translated" && !["machine", "human"].includes(d.translation_kind as string)) throw new Error("Missing translation attribution");
  } else if (d.content !== null || d.display_language !== "" || d.translation_kind !== "") throw new Error("Non-ready reading contains text");
  if (d.status === "original" && d.translation_kind !== "") throw new Error("Invalid original attribution");
  // Project public fields; unknown upstream properties never cross this boundary.
  return {
    id: d.id as number, source_name: d.source_name as string, original_url: url.href,
    original_language: d.original_language as string, original_title: d.original_title as string, author: d.author as string,
    published_at: d.published_at as string | null, source_updated_at: d.source_updated_at as string | null,
    content_version: d.content_version as number, scope: "title_summary", status: d.status as ReadingDocument["status"],
    reason: d.reason as string, target_language: d.target_language as string, display_language: d.display_language as string,
    original_available: d.original_available, translation_kind: d.translation_kind as ReadingDocument["translation_kind"],
    content: ready ? { title: (d.content as ReadingDocument["content"])!.title, summary: (d.content as ReadingDocument["content"])!.summary } : null,
  };
}
