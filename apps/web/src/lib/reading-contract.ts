export type ReadingDocument = {
  research?: ResearchReading;
  id: number;
  source_name: string;
  original_url: string;
  original_language: string;
  original_title: string;
  author: string;
  published_at: string | null;
  source_updated_at: string | null;
  content_version: number;
  scope: "title_summary" | "research_abstract";
  status: "original" | "translated" | "queued" | "pending" | "unavailable" | "failed";
  reason: string;
  target_language: string;
  display_language: string;
  original_available: boolean;
  translation_kind: "" | "machine" | "human";
  content: { title: string; summary: string } | null;
  partial_summary?: boolean;
  peer_reviewed?: boolean;
};

export type ResearchReading = {
  id: string;
  version: number;
  abstract: string;
  authors: string[];
  creator: string;
  categories: string[];
  license_url: string;
  announced_at: string | null;
  review_status: "unknown";
};

function parseResearch(value: unknown): ResearchReading {
  if (!value || typeof value !== "object") throw new Error("Invalid research metadata");
  const r = value as Record<string, unknown>;
  function text(key: string, max: number): string {
    const v = r[key];
    if (typeof v !== "string" || v.includes("\0") || Array.from(v).length > max) throw new Error("Invalid research text");
    return v;
  }
  function list(key: string, max: number, maxText: number): string[] {
    const v = r[key];
    if (!Array.isArray(v) || v.length > max || v.some((s) => typeof s !== "string" || !s.trim() || s.includes("\0") || Array.from(s).length > maxText)) throw new Error("Invalid research list");
    return [...v];
  }
  const id = text("id", 64), abstract = text("abstract", 32000), license = text("license_url", 2048);
  if (!id || !abstract.trim() || !Number.isSafeInteger(r.version) || (r.version as number) < 1 || (r.version as number) > 100000 || r.review_status !== "unknown") throw new Error("Invalid research identity");
  if (license) {
    const url = new URL(license);
    if (!["http:", "https:"].includes(url.protocol) || url.username || url.password || url.hash) throw new Error("Invalid license URL");
  }
  if (r.announced_at !== null && (typeof r.announced_at !== "string" || !Number.isFinite(Date.parse(r.announced_at)))) throw new Error("Invalid announcement date");
  const categories = list("categories", 32, 64);
  if (!categories.length) throw new Error("Missing research categories");
  return { id, abstract, version: r.version as number, authors: list("authors", 256, 500), creator: text("creator", 16000), categories, license_url: license, announced_at: r.announced_at as string | null, review_status: "unknown" };
}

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
  if (!["title_summary", "research_abstract"].includes(d.scope as string) || typeof d.original_available !== "boolean" || !["original", "translated", "queued", "pending", "unavailable", "failed"].includes(d.status as string)) throw new Error("Invalid reading state");
  if (!d.original_available && d.original_title !== "") throw new Error("Unadmitted original title");
  const ready = d.status === "original" || d.status === "translated";
  if (ready) {
    if (!d.content || typeof d.content !== "object" || !d.display_language || !d.original_available) throw new Error("Missing reading text");
    const content = d.content as Record<string, unknown>;
    if (typeof content.title !== "string" || !content.title.trim() || typeof content.summary !== "string") throw new Error("Invalid reading text");
    if (d.status === "translated" && !["machine", "human"].includes(d.translation_kind as string)) throw new Error("Missing translation attribution");
  } else if (d.content !== null || d.display_language !== "" || d.translation_kind !== "") throw new Error("Non-ready reading contains text");
  if (d.status === "original" && d.translation_kind !== "") throw new Error("Invalid original attribution");
  if (d.research !== undefined && (d.scope !== "research_abstract" || !ready)) throw new Error("Research abstract requires admitted reading");
  if (d.scope === "research_abstract" && ready) {
    if (d.research === undefined || (d.content as Record<string, unknown>).summary !== "" || (d.content as Record<string, unknown>).title !== d.original_title) throw new Error("Invalid abstract reading");
  }
  // Project public fields; unknown upstream properties never cross this boundary.
  return {
    ...(d.research === undefined ? {} : { research: parseResearch(d.research) }),
    id: d.id as number, source_name: d.source_name as string, original_url: url.href,
    original_language: d.original_language as string, original_title: d.original_title as string, author: d.author as string,
    published_at: d.published_at as string | null, source_updated_at: d.source_updated_at as string | null,
    content_version: d.content_version as number, scope: d.scope as ReadingDocument["scope"], status: d.status as ReadingDocument["status"],
    reason: d.reason as string, target_language: d.target_language as string, display_language: d.display_language as string,
    original_available: d.original_available, translation_kind: d.translation_kind as ReadingDocument["translation_kind"],
    content: ready ? { title: (d.content as ReadingDocument["content"])!.title, summary: (d.content as ReadingDocument["content"])!.summary } : null,
    ...(d.partial_summary === true ? { partial_summary: true } : {}),
    ...(d.peer_reviewed === true ? { peer_reviewed: true } : {}),
  };
}
