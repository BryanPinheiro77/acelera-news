"use client";

import { useActionState, useEffect, useRef, type ReactNode } from "react";
import { ChevronDownIcon, GearIcon } from "@radix-ui/react-icons";
import { setPlatformLanguage } from "@/app/actions/language";
import { useI18n } from "./i18n-provider";

const options = [{ value: "pt-BR", label: "Português" }, { value: "en", label: "English" }, { value: "es", label: "Español" }];

export function PreferencesControl({ children }: { children: ReactNode }) {
  const { locale, messages: m } = useI18n();
  const [state, action, pending] = useActionState(setPlatformLanguage, { error: false });
  const details = useRef<HTMLDetailsElement>(null);
  const restoreAfterSubmit = useRef(false);

  useEffect(() => {
    const element = details.current;
    if (!element || pending || !restoreAfterSubmit.current) return;
    restoreAfterSubmit.current = false;
    if (state.error) { element.querySelector<HTMLButtonElement>("form button:not(:disabled)")?.focus(); return; }
    element.open = false;
    element.querySelector("summary")?.focus();
  }, [locale, pending, state.error]);

  useEffect(() => {
    function closeOutside(event: PointerEvent | FocusEvent) {
      const element = details.current;
      if (element?.open && event.target instanceof Node && !element.contains(event.target) && !restoreAfterSubmit.current) element.open = false;
    }
    document.addEventListener("pointerdown", closeOutside);
    document.addEventListener("focusin", closeOutside);
    return () => {
      document.removeEventListener("pointerdown", closeOutside);
      document.removeEventListener("focusin", closeOutside);
    };
  }, []);

  return <details className="preferences-control" ref={details} onKeyDown={(event) => {
    if (event.key === "Escape" && details.current?.open) {
      details.current.open = false;
      details.current.querySelector("summary")?.focus();
    }
  }}>
    <summary title={m.preferences}><GearIcon className="preferences-icon" aria-hidden="true" /><span className="preferences-label">{m.preferences}</span><ChevronDownIcon className="preferences-chevron" aria-hidden="true" /></summary>
    <div className="preferences-popover">
      <section className="preference-section" aria-label={m.theme}><h2>{m.theme}</h2>{children}</section>
      <section className="preference-section" aria-label={m.platformLanguage}><h2>{m.platformLanguage}</h2>
      <p className="preference-help">{m.platformLanguageHelp}</p>
      <form action={action} onSubmit={() => { restoreAfterSubmit.current = true; }}><fieldset disabled={pending}><legend className="sr-only">{m.platformLanguage}</legend>
        {options.map((option) => <button key={option.value} name="locale" value={option.value} lang={option.value} aria-pressed={locale === option.value} disabled={locale === option.value}>{option.label}</button>)}
      </fieldset></form>
      {pending ? <p role="status">{m.languagePending}</p> : null}
      {state.error ? <p role="alert">{m.languageError}</p> : null}
      </section>
    </div>
  </details>;
}
