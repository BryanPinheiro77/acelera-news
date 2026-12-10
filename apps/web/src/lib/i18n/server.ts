import "server-only";
import { cache } from "react";
import { cookies } from "next/headers";
import { languageCookie, resolveLocale } from "./locales";
import { messagesFor } from "./messages";

export const getI18n = cache(async () => {
  const locale = resolveLocale((await cookies()).get(languageCookie)?.value);
  return { locale, messages: messagesFor(locale) };
});
