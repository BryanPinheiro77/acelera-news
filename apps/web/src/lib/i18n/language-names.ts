import type { Locale } from "./locales";

// Fixed names for the languages publications use. Intl.DisplayNames differs
// across engines (WebKit capitalizes and names dialects differently from
// Node), which broke hydration (#178), so the server and every browser render
// these exact strings.
const names: Record<Locale, Record<string, string>> = {
  "pt-BR": { "pt-BR": "português (Brasil)", pt: "português", en: "inglês", es: "espanhol" },
  en: { "pt-BR": "Portuguese (Brazil)", pt: "Portuguese", en: "English", es: "Spanish" },
  es: { "pt-BR": "portugués (Brasil)", pt: "portugués", en: "inglés", es: "español" },
};

// languageName returns the interface-language name of a language code, or
// undefined for a code outside the publications' languages.
export function languageName(locale: Locale, code: string): string | undefined {
  return names[locale][code];
}
