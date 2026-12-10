"use client";

import { createContext, useContext, useState, useRef, useMemo, type ReactNode } from "react";
import { useI18n } from "./i18n-provider";
import type { Locale } from "@/lib/i18n/locales";

export type ArticleChoice = "original" | Locale;
type Choices = Record<number, ArticleChoice>;
export type FeedReturn = { locale: Locale; minimumId: number | null; id: string; top: number; fallbackY: number; focus: boolean };
type FeedNavigation = { read: (locale: Locale) => FeedReturn | null; save: (value: FeedReturn) => void; clear: () => void };
const ReadingPreferences = createContext<{ choices: Choices; choose: (id: number, value?: ArticleChoice) => void; feedNavigation: FeedNavigation } | null>(null);

// Presentation state for this mounted tab, never a source of admission rights.
export function ReadingPreferencesProvider({ children }: { children: ReactNode }) {
  const { locale } = useI18n();
  const feedReturn = useRef<FeedReturn | null>(null);
  const feedNavigation = useMemo<FeedNavigation>(() => ({
    read: (locale) => feedReturn.current?.locale === locale ? feedReturn.current : null,
    save: (value) => { feedReturn.current = value; },
    clear: () => { feedReturn.current = null; },
  }), []);
  const [state, setState] = useState<{ locale: Locale; choices: Choices }>({ locale, choices: {} });
  // Reset before rendering descendants, avoiding a request with stale overrides
  // and preserving the navbar/action instance and its focus restoration.
  if (state.locale !== locale) setState({ locale, choices: {} });
  function choose(id: number, value?: ArticleChoice) {
    setState((current) => {
      const choices = { ...(current.locale === locale ? current.choices : {}) };
      if (value) choices[id] = value;
      else delete choices[id];
      return { locale, choices };
    });
  }
  return <ReadingPreferences value={{ choices: state.locale === locale ? state.choices : {}, choose, feedNavigation }}>{children}</ReadingPreferences>;
}

export function useReadingPreferences() {
  const value = useContext(ReadingPreferences);
  if (!value) throw new Error("ReadingPreferencesProvider is required");
  return value;
}
