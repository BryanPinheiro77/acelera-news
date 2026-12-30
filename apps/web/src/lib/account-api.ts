import { canonicalOrigin } from "./account-origin.ts";

type Operation = "register" | "verify" | "login" | "logout" | "session" | "delete" | "password/request-reset" | "password/reset" | "password/change";

export type AccountCall = (operation: Operation, method: "GET" | "POST", data?: Record<string, string | boolean>, token?: string) => Promise<Response | null>;

export const sessionCookie = process.env.NODE_ENV === "production" ? "__Host-acelera-session" : "acelera-session";
export const sessionCookieOptions = {
  path: "/", httpOnly: true, sameSite: "lax", secure: process.env.NODE_ENV === "production",
} as const;

/**
 * Calls Go on behalf of one reader. `client` is the address Caddy saw
 * (clientAddress), which Go uses for its per-client limits (#235).
 */
export function accountAPIFor(client: string | null): AccountCall {
  return async (operation, method, data, token) => {
    const origin = canonicalOrigin(process.env.API_ORIGIN ?? "http://127.0.0.1:8080");
    if (!origin) return null;
    const headers = new Headers();
    if (data) headers.set("content-type", "application/json");
    if (token) headers.set("authorization", `Bearer ${token}`);
    if (client) headers.set("x-acelera-client", client);
    try {
      return await fetch(`${origin}/v1/accounts/${operation}`, {
        method, headers, body: data ? JSON.stringify(data) : undefined,
        cache: "no-store", redirect: "error", signal: AbortSignal.timeout(6000),
      });
    } catch {
      return null;
    }
  };
}

/** Page reads (session, registration availability) are not limited per client. */
export const accountAPI: AccountCall = accountAPIFor(null);
