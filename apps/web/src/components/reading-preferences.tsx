"use client";

import { createContext, useContext, useState, useRef, useMemo, type ReactNode } from "react";
import { useI18n } from "./i18n-provider";
import { discoveryHref, type DiscoverySelection } from "@/lib/discovery";
import type { Locale } from "@/lib/i18n/locales";
import type { FeedPosition } from "@/lib/article-contract";

export type ArticleChoice = "original" | Locale;
type Choices = Record<number, ArticleChoice>;
export type FeedReturn = { locale: Locale; selection?: DiscoverySelection; articleId: number; cursor?: string; boundary: FeedPosition | null; id: string; top: number; fallbackY: number; focus: boolean };
type FeedNavigation = { read: (locale: Locale, selection?: DiscoverySelection) => FeedReturn | null; returnTo: (locale: Locale, articleId: number) => string; save: (value: FeedReturn) => void; clear: () => void };
const ReadingPreferences = createContext<{ choices: Choices; choose: (id: number, value?: ArticleChoice) => void; feedNavigation: FeedNavigation } | null>(null);

function origin(selection?: DiscoverySelection) { return selection ? discoveryHref(selection.area, selection.topics) : "/feed"; }

// Presentation state for this mounted tab, never a source of admission rights.
export function ReadingPreferencesProvider({ children }: { children: ReactNode }) {
  const { locale } = useI18n();
  const feedReturn = useRef<FeedReturn | null>(null);
  const feedNavigation = useMemo<FeedNavigation>(() => ({
    read: (locale, selection) => feedReturn.current?.locale === locale && origin(feedReturn.current.selection) === origin(selection) ? feedReturn.current : null,
    returnTo: (locale, articleId) => feedReturn.current?.locale === locale && feedReturn.current.articleId === articleId ? origin(feedReturn.current.selection) : "/feed",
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
