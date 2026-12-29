"use client";

import { useI18n } from "./i18n-provider";
import { HeaderMenu } from "./header-menu";
import { ThemeControl, themeIcons, useTheme } from "./theme-control";

/** The theme, visible in the header with its current choice (issue #214). */
export function ThemeMenu() {
  const { messages: m } = useI18n();
  const theme = useTheme();
  const Icon = themeIcons[theme];
  const names = { system: m.themeSystem, light: m.themeLight, dark: m.themeDark };
  return <HeaderMenu className="theme-menu" label={`${m.theme}: ${names[theme]}`} summary={<Icon aria-hidden="true" />}>
    <section className="preference-section" aria-label={m.theme}><h2>{m.theme}</h2><ThemeControl showLabels /></section>
  </HeaderMenu>;
}
