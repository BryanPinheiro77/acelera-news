"use server";

import { cookies, headers } from "next/headers";
import { redirect } from "next/navigation";
import { accountOrigin, allowsAccountMutation } from "@/lib/account-origin";
import { accountAPI, sessionCookie, sessionCookieOptions } from "@/lib/account-api";

type Result = "ready" | "sent" | "verified" | "invalid" | "limited" | "unavailable";

async function allowed() {
  return allowsAccountMutation(await headers(), accountOrigin());
}

function field(data: FormData, name: string): string {
  const value = data.get(name);
  return typeof value === "string" ? value : "";
}

function failure(response: Response | null): Result {
  if (response?.status === 400 || response?.status === 401) return "invalid";
  if (response?.status === 429) return "limited";
  return "unavailable";
}

export async function registerAccount(_previous: Result, data: FormData): Promise<Result> {
  if (!await allowed()) return "unavailable";
  const response = await accountAPI("register", "POST", { email: field(data, "email") });
  return response?.status === 202 ? "sent" : failure(response);
}

export async function verifyAccount(_previous: Result, data: FormData): Promise<Result> {
  if (!await allowed()) return "unavailable";
  const response = await accountAPI("verify", "POST", { token: field(data, "token").trim(), password: field(data, "password") });
  return response?.status === 204 ? "verified" : failure(response);
}

export async function loginAccount(_previous: Result, data: FormData): Promise<Result> {
  if (!await allowed()) return "unavailable";
  const response = await accountAPI("login", "POST", { email: field(data, "email"), password: field(data, "password") });
  if (response?.status !== 200) return failure(response);
  const payload: { token?: unknown } | null = await response.json().catch(() => null);
  if (typeof payload?.token !== "string" || !/^[A-Za-z0-9_-]{43}$/.test(payload.token)) return "unavailable";
  (await cookies()).set(sessionCookie, payload.token, { ...sessionCookieOptions, maxAge: 7 * 24 * 60 * 60 });
  redirect("/account");
}

export async function logoutAccount(): Promise<Result> {
  if (!await allowed()) return "unavailable";
  const jar = await cookies();
  const token = jar.get(sessionCookie)?.value;
  if (token && (await accountAPI("logout", "POST", undefined, token))?.status !== 204) return "unavailable";
  jar.set(sessionCookie, "", { ...sessionCookieOptions, maxAge: 0 });
  redirect("/account");
}

export async function refreshAccountSession() {
  if (!await allowed()) return;
  const token = (await cookies()).get(sessionCookie)?.value;
  if (token) await accountAPI("session", "POST", undefined, token);
}
