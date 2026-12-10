"use client";

import { useSyncExternalStore } from "react";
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

export function ThemeControl() {
  const theme = useSyncExternalStore<Theme>(subscribe, getTheme, () => "system");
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
    { value: "system", label: "Sistema", Icon: DesktopIcon },
    { value: "light", label: "Claro", Icon: SunIcon },
    { value: "dark", label: "Escuro", Icon: MoonIcon },
  ] as const;

  return (
    <div className="theme-control" role="group" aria-label="Tema">
      {options.map((option) => (
        <button
          key={option.value}
          type="button"
          aria-label={`Tema: ${option.label}`}
          aria-pressed={theme === option.value}
          data-theme-option={option.value}
          title={option.label}
          onClick={(event) => selectTheme(option.value, event.currentTarget)}
        >
          <option.Icon aria-hidden="true" />
        </button>
      ))}
    </div>
  );
}
