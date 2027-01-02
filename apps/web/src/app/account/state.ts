import "server-only";

import { cookies } from "next/headers";
import { accountAPI, sessionCookie } from "@/lib/account-api";

export type AccountState = {
  email: string | null;
  /** A session cookie exists but the API could not confirm it. */
  unavailable: boolean;
  newsletterErasure: boolean;
};

export async function accountState(): Promise<AccountState> {
  const token = (await cookies()).get(sessionCookie)?.value;
  if (!token) return { email: null, unavailable: false, newsletterErasure: false };
  const session = await accountAPI("session", "GET", undefined, token);
  const payload: { email?: unknown; newsletterErasure?: unknown } | null = session?.ok ? await session.json().catch(() => null) : null;
  const email = typeof payload?.email === "string" ? payload.email : null;
  return {
    email,
    unavailable: !email && session?.status !== 401,
    newsletterErasure: Boolean(email) && payload?.newsletterErasure === "available",
  };
}

/** Registration and password reset need account email to be configured. */
export async function emailFlowsAvailable(): Promise<boolean> {
  return (await accountAPI("register", "GET"))?.status === 204;
}
