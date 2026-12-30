import { allowsAccountMutation } from "./account-origin.ts";
import { sessionCookie, sessionCookieOptions, type AccountCall } from "./account-api.ts";
import { languageCookie, resolveLocale } from "./i18n/locales.ts";

// Account Server Action logic without Next.js request APIs, so tests can drive it
// with plain headers, a cookie jar and a fake Go API. actions.ts supplies the real ones.

export type Result = "ready" | "sent" | "verified" | "reset-sent" | "reset" | "changed" | "invalid" | "breached" | "limited" | "unavailable";

export type CookieJar = {
  get(name: string): { value: string } | undefined;
  set(name: string, value: string, options: typeof sessionCookieOptions & { maxAge: number }): void;
};

export type AccountRequest = {
  headers: Pick<Headers, "get">;
  origin: string | null;
  cookies: CookieJar;
  api: AccountCall;
};

const sessionMaxAge = 7 * 24 * 60 * 60;

export function field(data: FormData, name: string): string {
  const value = data.get(name);
  return typeof value === "string" ? value : "";
}

function failure(response: Response | null): Result {
  if (response?.status === 400 || response?.status === 401) return "invalid";
  if (response?.status === 422) return "breached";
  if (response?.status === 429) return "limited";
  return "unavailable";
}

function clearSession(cookies: CookieJar) {
  cookies.set(sessionCookie, "", { ...sessionCookieOptions, maxAge: 0 });
}

async function storeSession(cookies: CookieJar, response: Response | null): Promise<Result | null> {
  if (response?.status !== 200) return failure(response);
  const payload: { token?: unknown } | null = await response.json().catch(() => null);
  if (typeof payload?.token !== "string" || !/^[A-Za-z0-9_-]{43}$/.test(payload.token)) return "unavailable";
  cookies.set(sessionCookie, payload.token, { ...sessionCookieOptions, maxAge: sessionMaxAge });
  return null;
}

/** The email goes out in the interface language the reader chose (#234). */
function emailLocale(request: AccountRequest) {
  return resolveLocale(request.cookies.get(languageCookie)?.value);
}

/** Every mutation first checks the request origin; a rejected one never calls Go. */
function allowed(request: AccountRequest) {
  return allowsAccountMutation(request.headers, request.origin);
}

export async function register(request: AccountRequest, data: FormData): Promise<Result> {
  if (!allowed(request)) return "unavailable";
  const response = await request.api("register", "POST", { email: field(data, "email"), locale: emailLocale(request) });
  return response?.status === 202 ? "sent" : failure(response);
}

export async function verify(request: AccountRequest, data: FormData): Promise<Result> {
  if (!allowed(request)) return "unavailable";
  const response = await request.api("verify", "POST", { token: field(data, "token").trim(), password: field(data, "password") });
  return response?.status === 204 ? "verified" : failure(response);
}

/** Returns null once the session cookie is set; the caller then redirects. */
export async function login(request: AccountRequest, data: FormData): Promise<Result | null> {
  if (!allowed(request)) return "unavailable";
  const response = await request.api("login", "POST", { email: field(data, "email"), password: field(data, "password") });
  return storeSession(request.cookies, response);
}

export async function requestReset(request: AccountRequest, data: FormData): Promise<Result> {
  if (!allowed(request)) return "unavailable";
  const response = await request.api("password/request-reset", "POST", { email: field(data, "email"), locale: emailLocale(request) });
  return response?.status === 202 ? "reset-sent" : failure(response);
}

export async function reset(request: AccountRequest, data: FormData): Promise<Result> {
  if (!allowed(request)) return "unavailable";
  const response = await request.api("password/reset", "POST", { token: field(data, "token").trim(), password: field(data, "password") });
  return response?.status === 204 ? "reset" : failure(response);
}

/** Go rotates the session on a password change; the new token replaces the cookie. */
export async function changePassword(request: AccountRequest, data: FormData): Promise<Result> {
  if (!allowed(request)) return "unavailable";
  const token = request.cookies.get(sessionCookie)?.value;
  if (!token) return "invalid";
  const response = await request.api("password/change", "POST", {
    currentPassword: field(data, "currentPassword"),
    password: field(data, "password"),
  }, token);
  return await storeSession(request.cookies, response) ?? "changed";
}

/** Returns null once Go revoked the session and the cookie is cleared. */
export async function logout(request: AccountRequest): Promise<Result | null> {
  if (!allowed(request)) return "unavailable";
  const token = request.cookies.get(sessionCookie)?.value;
  if (token && (await request.api("logout", "POST", undefined, token))?.status !== 204) return "unavailable";
  clearSession(request.cookies);
  return null;
}

/**
 * Permanent deletion (ADR 0023). The checkbox must be checked; the newsletter is
 * kept unless the reader explicitly chose to unsubscribe. The cookie is cleared
 * only after Go answers 204. Returns null on success; the caller then redirects.
 */
export async function deleteAccount(request: AccountRequest, data: FormData): Promise<Result | null> {
  if (!allowed(request)) return "unavailable";
  const token = request.cookies.get(sessionCookie)?.value;
  if (!token || field(data, "confirm") !== "yes") return "invalid";
  const response = await request.api("delete", "POST", {
    currentPassword: field(data, "currentPassword"),
    confirm: true,
    unsubscribeNewsletter: field(data, "newsletter") === "unsubscribe",
  }, token);
  if (response?.status !== 204) return failure(response);
  clearSession(request.cookies);
  return null;
}

/** Extends the idle window; a session Go no longer accepts loses its cookie. */
export async function refresh(request: AccountRequest): Promise<void> {
  if (!allowed(request)) return;
  const token = request.cookies.get(sessionCookie)?.value;
  if (!token) return;
  if ((await request.api("session", "POST", undefined, token))?.status === 401) clearSession(request.cookies);
}
