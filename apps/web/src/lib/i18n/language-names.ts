import type { Locale } from "./locales";

// Fixed names for the languages publications use. Intl.DisplayNames differs
// across engines (WebKit capitalizes and names dialects differently from
// Node), which broke hydration (#178), so the server and every browser render
// these exact strings.
const names: Record<Locale, ReadonlyMap<string, string>> = {
  "pt-BR": new Map([["pt-BR", "português (Brasil)"], ["pt", "português"], ["en", "inglês"], ["es", "espanhol"]]),
  en: new Map([["pt-BR", "Portuguese (Brazil)"], ["pt", "Portuguese"], ["en", "English"], ["es", "Spanish"]]),
  es: new Map([["pt-BR", "portugués (Brasil)"], ["pt", "portugués"], ["en", "inglés"], ["es", "español"]]),
};

// languageName returns the interface-language name of a language code: the
// fixed name of the code or of its base language (en-US is English, pt-PT
// Portuguese), else Intl's name with the locale's capitalization, which
// engines may still word differently for these rarer languages. It returns
// undefined for codes that name no language.
export function languageName(locale: Locale, code: string): string | undefined {
  let canonical: string;
  try {
    [canonical] = Intl.getCanonicalLocales(code);
  } catch {
    return undefined;
  }
  if (!canonical || canonical === "und") return undefined;
  const fixed = names[locale].get(canonical) ?? names[locale].get(canonical.split("-")[0]);
  if (fixed) return fixed;
  let name: string | undefined;
  try {
    name = new Intl.DisplayNames([locale], { type: "language", fallback: "none" }).of(canonical);
  } catch {
    return undefined;
  }
  if (!name) return undefined;
  const first = locale === "en" ? name[0].toLocaleUpperCase(locale) : name[0].toLocaleLowerCase(locale);
  return first + name.slice(1);
}
