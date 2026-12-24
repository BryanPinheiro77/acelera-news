import { isLocale } from "./i18n/locales.ts";
import { isTopic, type DiscoverySelection } from "./discovery.ts";

/** How a news story was published (ADR 0057). */
export type Confirmation = "confirmed" | "reported" | "official";

export function isConfirmation(value: unknown): value is Confirmation { return value === "confirmed" || value === "reported" || value === "official"; }

/** Another source's report of the same story (ADR 0067). */
export type AlsoIn = { id: number; source_name: string };

/**
 * Keeps the well-formed grouped reports, at most five; a malformed one is
 * dropped because the story reads correctly without it.
 */
export function parseAlsoIn(value: unknown): AlsoIn[] | undefined {
  if (!Array.isArray(value)) return undefined;
  const out: AlsoIn[] = [];
  for (const entry of value.slice(0, 5)) {
    if (!entry || typeof entry !== "object") continue;
    const { id, source_name: name } = entry as Record<string, unknown>;
    if (typeof id !== "number" || !Number.isSafeInteger(id) || id < 1 || typeof name !== "string" || !name.trim()) continue;
    out.push({ id, source_name: name.slice(0, 80) });
  }
  return out.length > 0 ? out : undefined;
}

/**
 * The feed selection that finds publications related to a reading (issue
 * #215): its area and topics. Unclassified readings have none.
 */
export function relatedSelection(contentType: unknown, topics: unknown): DiscoverySelection | undefined {
  const area = contentType === "paper" ? "papers" : contentType === "news" || contentType === "security-advisory" ? "news" : undefined;
  if (!area || !Array.isArray(topics)) return undefined;
  const valid = [...new Set(topics.filter((topic): topic is string => typeof topic === "string" && isTopic(topic)))].sort();
  return valid.length ? { area, topics: valid as DiscoverySelection["topics"] } : undefined;
}

export type ReadingDocument = {
  research?: ResearchReading;
  advisory?: AdvisoryReading;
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
  confirmation?: Confirmation;
  body?: ArticleBody;
  /** The kind of body still expected in this language, when none exists yet. */
  body_pending?: ArticleBody["kind"];
  also_in?: AlsoIn[];
  // The current classification, for related publications (issue #215).
  content_type?: ReadingContentType;
  topics?: DiscoverySelection["topics"];
};

type ReadingContentType = "news" | "paper" | "security-advisory";

/**
 * AI-written text credited to its pages: a news retelling (ADR 0058) or, for
 * papers and advisories, an explanation whose paragraphs carry their part,
 * 1 to 4, in order (ADR 0064).
 */
export type ArticleBody = {
  kind: "news" | "paper" | "advisory";
  language: string;
  paragraphs: string[];
  sections?: number[];
  sources: { url: string; name: string; role: "original" | "corroborating" | "record" | "paper" }[];
};

const bodyRoles = ["original", "corroborating", "record", "paper"];

// Explanations cover all four parts in order, one or two paragraphs each.
function validSections(value: unknown, paragraphs: number): value is number[] {
  if (!Array.isArray(value) || value.length !== paragraphs || paragraphs < 4) return false;
  let last = 0, inPart = 0;
  for (const part of value) {
    inPart = part === last ? inPart + 1 : 1;
    if (!Number.isInteger(part) || part < last || part > last + 1 || part < 1 || inPart > 2) return false;
    last = part;
  }
  return last === 4;
}

// Mirrors the Go contract (articlebody): 3–8 paragraphs of at most 1,500
// characters, 6,000 in total, in the locale of the displayed language.
function parseBody(value: unknown, displayLanguage: string): ArticleBody | undefined {
  if (!value || typeof value !== "object") return undefined;
  const b = value as Record<string, unknown>;
  const kind = b.kind ?? "news"; // Responses from before ADR 0064 carry no kind.
  if (kind !== "news" && kind !== "paper" && kind !== "advisory") return undefined;
  if (!isLocale(b.language) || b.language !== bodyLocale(displayLanguage) || !Array.isArray(b.paragraphs) || !Array.isArray(b.sources)) return undefined;
  if (kind === "news" ? b.sections !== undefined : !validSections(b.sections, b.paragraphs.length)) return undefined;
  if (b.paragraphs.length < 3 || b.paragraphs.length > 8 || b.sources.length < 1 || b.sources.length > 9) return undefined;
  let total = 0;
  for (const p of b.paragraphs as unknown[]) {
    if (typeof p !== "string" || !p.trim()) return undefined;
    const length = [...p].length;
    if (length > 1500) return undefined;
    total += length;
  }
  if (total > 6000) return undefined;
  const sources: ArticleBody["sources"] = [];
  for (const raw of b.sources as unknown[]) {
    if (!raw || typeof raw !== "object") return undefined;
    const s = raw as Record<string, unknown>;
    if (typeof s.url !== "string" || typeof s.name !== "string" || !s.name.trim() || !bodyRoles.includes(s.role as string)) return undefined;
    let url: URL;
    try { url = new URL(s.url); } catch { return undefined; }
    if (url.protocol !== "https:" || url.username || url.password) return undefined;
    sources.push({ url: url.href, name: s.name, role: s.role as ArticleBody["sources"][number]["role"] });
  }
  return { kind, language: b.language, paragraphs: (b.paragraphs as string[]).map((p) => p.trim()),
    ...(kind === "news" ? {} : { sections: b.sections as number[] }), sources };
}

/** The locale a body is written in for a displayed language (see Go reading.bodyLanguage). */
function bodyLocale(display: string): string {
  const lower = display.toLowerCase();
  if (lower.startsWith("pt")) return "pt-BR";
  if (lower === "en" || lower.startsWith("en-")) return "en";
  if (lower === "es" || lower.startsWith("es-")) return "es";
  return "";
}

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

// CISA's public KEV catalog record (English), shown in full by the reader.
export type AdvisoryReading = {
  cve_id: string;
  vendor: string;
  product: string;
  name: string;
  date_added: string;
  description: string;
  forensic_triage: string;
  required_action: string;
  due_date: string;
  ransomware_use: string;
  notes: string;
  cwes: string[];
  nvd_url: string;
};

// A real UTC calendar day: 2026-02-31 or 2026-99-99 never reach Intl.
export function isCalendarDay(value: unknown): value is string {
  if (typeof value !== "string" || !/^\d{4}-\d{2}-\d{2}$/.test(value)) return false;
  const date = new Date(`${value}T00:00:00Z`);
  return Number.isFinite(date.getTime()) && date.toISOString().slice(0, 10) === value;
}

function parseAdvisory(value: unknown): AdvisoryReading {
  if (!value || typeof value !== "object") throw new Error("Invalid advisory");
  const r = value as Record<string, unknown>;
  const text = (key: string, max: number): string => {
    const v = r[key];
    if (typeof v !== "string" || v.includes("\0") || Array.from(v).length > max) throw new Error("Invalid advisory text");
    return v;
  };
  const day = (key: string): string => {
    const v = text(key, 10);
    if (!isCalendarDay(v)) throw new Error("Invalid advisory date");
    return v;
  };
  const cve = text("cve_id", 32);
  if (!/^CVE-\d{4}-\d{4,19}$/.test(cve) || r.nvd_url !== `https://nvd.nist.gov/vuln/detail/${cve}`) throw new Error("Invalid advisory identity");
  const cwes = r.cwes;
  if (!Array.isArray(cwes) || cwes.length > 64 || cwes.some((c) => typeof c !== "string" || !/^CWE-\d{1,19}$/.test(c))) throw new Error("Invalid advisory weaknesses");
  return { cve_id: cve, vendor: text("vendor", 500), product: text("product", 500), name: text("name", 450), date_added: day("date_added"),
    description: text("description", 16000), forensic_triage: text("forensic_triage", 100),
    required_action: text("required_action", 16000), due_date: day("due_date"), ransomware_use: text("ransomware_use", 100), notes: text("notes", 16000),
    cwes: [...cwes] as string[], nvd_url: r.nvd_url as string };
}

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
  // A body is written in its own language, so it may arrive before the
  // title/summary translation does; it is then in the target language.
  const body = ready ? parseBody(d.body, d.display_language as string)
    : d.original_available && d.scope === "title_summary" ? parseBody(d.body, d.target_language as string) : undefined;
  const alsoIn = parseAlsoIn(d.also_in);
  const related = relatedSelection(d.content_type, d.topics);
  // Project public fields; unknown upstream properties never cross this boundary.
  return {
    ...(d.research === undefined ? {} : { research: parseResearch(d.research) }),
    ...(d.advisory === undefined ? {} : { advisory: parseAdvisory(d.advisory) }),
    id: d.id as number, source_name: d.source_name as string, original_url: url.href,
    original_language: d.original_language as string, original_title: d.original_title as string, author: d.author as string,
    published_at: d.published_at as string | null, source_updated_at: d.source_updated_at as string | null,
    content_version: d.content_version as number, scope: d.scope as ReadingDocument["scope"], status: d.status as ReadingDocument["status"],
    reason: d.reason as string, target_language: d.target_language as string, display_language: d.display_language as string,
    original_available: d.original_available, translation_kind: d.translation_kind as ReadingDocument["translation_kind"],
    content: ready ? { title: (d.content as ReadingDocument["content"])!.title, summary: (d.content as ReadingDocument["content"])!.summary } : null,
    ...(d.partial_summary === true ? { partial_summary: true } : {}),
    ...(d.peer_reviewed === true ? { peer_reviewed: true } : {}),
    ...(isConfirmation(d.confirmation) ? { confirmation: d.confirmation } : {}),
    // A malformed body is dropped: the summary still reads correctly.
    ...(body ? { body } : {}),
    ...(!body && (d.body_pending === "news" || d.body_pending === "paper" || d.body_pending === "advisory") ? { body_pending: d.body_pending } : {}),
    ...(alsoIn ? { also_in: alsoIn } : {}),
    // Both or neither, so a re-parse of this projection finds them again.
    ...(related ? { content_type: d.content_type as ReadingContentType, topics: related.topics } : {}),
  };
}
