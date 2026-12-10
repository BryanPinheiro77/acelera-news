export const locales = ["pt-BR", "en", "es"] as const;
export type Locale = typeof locales[number];
export const languageCookie = "acelera-news-language";

export function isLocale(value: unknown): value is Locale {
  return typeof value === "string" && locales.includes(value as Locale);
}

export function resolveLocale(value: unknown): Locale {
  return isLocale(value) ? value : "pt-BR";
}
