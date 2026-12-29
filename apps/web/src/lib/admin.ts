import "server-only";
import { clientAddress } from "./article-upstream.ts";

// The admin session cookie (ADR 0060). __Host- requires HTTPS, so local
// development uses a plain name. The token is opaque; Go validates it.
export const adminCookie = process.env.NODE_ENV === "production" ? "__Host-acelera-admin" : "acelera-admin";
export const adminCookieOptions = {
  path: "/", httpOnly: true, sameSite: "strict", secure: process.env.NODE_ENV === "production", maxAge: 12 * 60 * 60,
} as const;

const MAX_RESPONSE_BYTES = 2 * 1024 * 1024;

export type AdminResult = "invalid" | "limited" | "unavailable" | null;

export async function adminRequest(path: "login" | "logout" | "overview", init: { token?: string; body?: unknown; incoming?: Pick<Headers, "get"> }): Promise<Response | null> {
  const origin = process.env.API_ORIGIN ?? "http://127.0.0.1:8080";
  const headers = new Headers({ Accept: "application/json" });
  if (init.token) headers.set("Authorization", `Bearer ${init.token}`);
  if (init.body !== undefined) headers.set("Content-Type", "application/json");
  const client = init.incoming ? clientAddress({ headers: init.incoming }) : null;
  if (client) headers.set("X-Acelera-Client", client);
  try {
    return await fetch(new URL(`/v1/admin/${path}`, origin), {
      method: path === "overview" ? "GET" : "POST", headers,
      body: init.body === undefined ? undefined : JSON.stringify(init.body),
      cache: "no-store", redirect: "error", signal: AbortSignal.timeout(8000),
    });
  } catch {
    return null;
  }
}

export async function boundedJSON(response: Response): Promise<unknown> {
  const length = Number(response.headers.get("content-length") ?? 0);
  if (length > MAX_RESPONSE_BYTES) throw new Error("Response too large");
  const text = await response.text();
  if (text.length > MAX_RESPONSE_BYTES) throw new Error("Response too large");
  return JSON.parse(text);
}

export type Counts = Record<string, number>;
export type Subscriber = { email: string; state: "active" | "pending"; created_at: string; confirmed_at: string | null };
export type SourceActivity = { id: string; name: string; collected_7d: number; published_7d: number; last_collected_at: string | null };
export type ProviderTotals = { operation: string; attempts: number; succeeded: number; failed: number; possibly_sent: number; estimated_charge_usd_nanos: string };
export type WithheldItem = { id: number; source: string; title: string; url: string; reason: string; collected_at: string; checked_at: string | null };
export type HostResources = {
  cpu_percent: number; memory_total_bytes: number; memory_used_bytes: number; disk_total_bytes: number; disk_used_bytes: number;
  load: [number, number, number]; cpus: number; uptime_seconds: number;
};
export type ContainerResources = { name: string; cpu_percent: string; memory_usage: string; memory_percent: string };
export type Resources = { host: HostResources | null; containers: ContainerResources[] | null; containers_sampled_at: string | null };
type Money = { estimated_used_usd_nanos: number; remaining_usd_nanos: number };
export type Overview = {
  newsletter: { active: number; pending: number; canceled: number; last_edition_at: string | null; deliveries_accepted_30d: number; deliveries_rejected_30d: number; subscribers: Subscriber[] };
  articles: { collected: number; published: number; published_24h_by_reason: Counts; withheld_24h_by_reason: Counts; unchecked_news_7d: number; oldest_unchecked_news_7d: string | null };
  sources: SourceActivity[];
  stored_translations: Counts;
  article_bodies: Counts;
  withheld_7d: WithheldItem[];
  withheld_7d_partial: boolean;
  pipeline_24h: {
    verification: Counts; publication: Counts; translation: Counts; collection: Counts;
    provider_attempts: ProviderTotals[];
    allowances_as_of_utc: { halted: boolean; utc_day: Money & { used_attempts: number; remaining_attempts: number }; utc_month: Money };
  };
  resources: Resources | null;
};

const isRecord = (value: unknown): value is Record<string, unknown> => typeof value === "object" && value !== null && !Array.isArray(value);

// A shape check on the trusted Go response: it fails closed on a contract
// change instead of rendering undefined values.
export function isOverview(value: unknown): value is Overview {
  if (!isRecord(value) || !isRecord(value.newsletter) || !isRecord(value.articles) || !isRecord(value.pipeline_24h)) return false;
  const pipeline = value.pipeline_24h;
  return Array.isArray(value.newsletter.subscribers) && Array.isArray(value.sources) &&
    isRecord(value.stored_translations) && isRecord(value.article_bodies) && Array.isArray(value.withheld_7d) && typeof value.withheld_7d_partial === "boolean" &&
    (value.resources === null || isRecord(value.resources)) &&
    Array.isArray(pipeline.provider_attempts) && isRecord(pipeline.allowances_as_of_utc) &&
    isRecord(pipeline.verification) && isRecord(pipeline.publication) && isRecord(pipeline.translation);
}
