"use client";

import { useActionState, useEffect, useRef } from "react";
import { GlobeIcon } from "@radix-ui/react-icons";
import { setPlatformLanguage } from "@/app/actions/language";
import { useI18n } from "./i18n-provider";

const options = [{ value: "pt-BR", label: "Português" }, { value: "en", label: "English" }, { value: "es", label: "Español" }];

export function LanguageControl() {
  const { locale, messages: m } = useI18n();
  const [state, action, pending] = useActionState(setPlatformLanguage, { error: false });
  const details = useRef<HTMLDetailsElement>(null);
  const restoreAfterSubmit = useRef(false);

  useEffect(() => {
    const element = details.current;
    if (!element || pending || !restoreAfterSubmit.current) return;
    restoreAfterSubmit.current = false;
    if (state.error) { element.querySelector<HTMLButtonElement>("button:not(:disabled)")?.focus(); return; }
    element.open = false;
    element.querySelector("summary")?.focus();
  }, [locale, pending, state.error]);

  return <details className="language-control" ref={details} onKeyDown={(event) => {
    if (event.key === "Escape" && details.current?.open) {
      details.current.open = false;
      details.current.querySelector("summary")?.focus();
    }
  }}>
    <summary aria-label={`${m.language}: ${locale}`} title={m.language}><GlobeIcon aria-hidden="true" /><span>{locale === "pt-BR" ? "PT" : locale.toUpperCase()}</span></summary>
    <div className="language-popover">
      <form action={action} onSubmit={() => { restoreAfterSubmit.current = true; }}><fieldset disabled={pending}><legend className="sr-only">{m.language}</legend>
        {options.map((option) => <button key={option.value} name="locale" value={option.value} lang={option.value} aria-pressed={locale === option.value} disabled={locale === option.value}>{option.label}</button>)}
      </fieldset></form>
      {pending ? <p role="status">{m.languagePending}</p> : null}
      {state.error ? <p role="alert">{m.languageError}</p> : null}
    </div>
  </details>;
}
