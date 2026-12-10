"use server";

import { cookies } from "next/headers";
import { isLocale, languageCookie } from "@/lib/i18n/locales";

// This cookie controls presentation, not identity or authorization.
export async function setPlatformLanguage(_previous: { error: boolean }, data: FormData) {
  const locale = data.get("locale");
  if (!isLocale(locale)) return { error: true };
  try {
    (await cookies()).set(languageCookie, locale, {
      path: "/", maxAge: 31536000, httpOnly: true, sameSite: "lax",
      secure: process.env.NODE_ENV === "production",
    });
    return { error: false };
  } catch {
    return { error: true };
  }
}
