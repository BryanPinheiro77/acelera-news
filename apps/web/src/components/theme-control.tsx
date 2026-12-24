"use client";

import { useSyncExternalStore } from "react";
import { useI18n } from "./i18n-provider";
import { DesktopIcon, SunIcon, MoonIcon } from "@radix-ui/react-icons";
import { useThemeReveal } from "@/components/use-theme-reveal";

type Theme = "system" | "light" | "dark";
const themeKey = "acelera-news-theme";

function isTheme(value: string | null): value is Theme {
  return value === "system" || value === "light" || value === "dark";
}

function getTheme(): Theme {
  const value = document.documentElement.getAttribute("data-theme");
  return isTheme(value) ? value : "system";
}

function subscribe(onChange: () => void) {
  const onStorage = (event: StorageEvent) => {
    if (event.key !== themeKey && event.key !== null) return;
    document.documentElement.setAttribute("data-theme", isTheme(event.newValue) ? event.newValue : "system");
    onChange();
  };
  window.addEventListener("acelera-theme-change", onChange);
  window.addEventListener("storage", onStorage);
  return () => {
    window.removeEventListener("acelera-theme-change", onChange);
    window.removeEventListener("storage", onStorage);
  };
}

/** The reader's theme preference; "system" until the browser reports one. */
export function useTheme(): Theme {
  return useSyncExternalStore<Theme>(subscribe, getTheme, () => "system");
}

export const themeIcons = { system: DesktopIcon, light: SunIcon, dark: MoonIcon } as const;

export function ThemeControl({ showLabels = false }: { showLabels?: boolean }) {
  const { messages: m } = useI18n();
  const theme = useTheme();
  const reveal = useThemeReveal();

  function selectTheme(value: Theme, button: HTMLButtonElement) {
    if (value === theme) return;
    const deviceDark = window.matchMedia("(prefers-color-scheme: dark)").matches;
    const isDark = (preference: Theme) => preference === "dark" || (preference === "system" && deviceDark);
    if (isDark(value) === isDark(theme)) {
      changeTheme(value);
      return;
    }
    void reveal(() => changeTheme(value), button);
  }

  function changeTheme(value: string) {
    if (!isTheme(value)) return;
    document.documentElement.setAttribute("data-theme", value);
    try {
      localStorage.setItem(themeKey, value);
    } catch {
      // Theme selection still works when browser storage is unavailable.
    }
    window.dispatchEvent(new Event("acelera-theme-change"));
  }

  const options = [
    { value: "system", label: m.themeSystem, Icon: DesktopIcon },
    { value: "light", label: m.themeLight, Icon: SunIcon },
    { value: "dark", label: m.themeDark, Icon: MoonIcon },
  ] as const;

  return (
    <div className="theme-control" role="group" aria-label={m.theme}>
      {options.map((option) => (
        <button
          key={option.value}
          type="button"
          aria-label={`${m.theme}: ${option.label}`}
          aria-pressed={theme === option.value}
          data-theme-option={option.value}
          title={option.label}
          onClick={(event) => selectTheme(option.value, event.currentTarget)}
        >
          <option.Icon aria-hidden="true" />
          {showLabels ? <span>{option.label}</span> : null}
        </button>
      ))}
    </div>
  );
}
