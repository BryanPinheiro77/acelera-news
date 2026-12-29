"use server";

import { cookies, headers } from "next/headers";
import { redirect } from "next/navigation";
import { adminCookie, adminCookieOptions, adminRequest, boundedJSON, type AdminResult } from "@/lib/admin";
import { allowsAdminMutation } from "@/lib/admin-origin";

export async function loginAdmin(_previous: AdminResult, data: FormData): Promise<AdminResult> {
  const incoming = await headers();
  if (!allowsAdminMutation(incoming)) return "unavailable";
  const password = data.get("password");
  if (typeof password !== "string" || password.length === 0 || password.length > 1024) return "invalid";
  const response = await adminRequest("login", { body: { password }, incoming });
  if (response?.status === 401 || response?.status === 400) return "invalid";
  if (response?.status === 429) return "limited";
  if (response?.status !== 200) return "unavailable";
  const payload = await boundedJSON(response).catch(() => null);
  const token = typeof payload === "object" && payload !== null && "token" in payload ? payload.token : null;
  if (typeof token !== "string" || !/^[A-Za-z0-9_-]{43}$/.test(token)) return "unavailable";
  (await cookies()).set(adminCookie, token, adminCookieOptions);
  redirect("/admin");
}

export async function logoutAdmin(): Promise<void> {
  if (!allowsAdminMutation(await headers())) return;
  const jar = await cookies();
  const token = jar.get(adminCookie)?.value;
  // The cookie goes even if Go is unreachable; the session then idles out.
  if (token) await adminRequest("logout", { token });
  jar.set(adminCookie, "", { ...adminCookieOptions, maxAge: 0 });
  redirect("/admin");
}
