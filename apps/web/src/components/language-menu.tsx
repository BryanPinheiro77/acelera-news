"use client";

import { useActionState, useEffect, useRef } from "react";
import { GlobeIcon } from "@radix-ui/react-icons";
import { setPlatformLanguage } from "@/app/actions/language";
import { useI18n } from "./i18n-provider";
import { HeaderMenu } from "./header-menu";

const options = [{ value: "pt-BR", label: "Português", short: "PT" }, { value: "en", label: "English", short: "EN" }, { value: "es", label: "Español", short: "ES" }];

/** The platform language, visible in the header (issue #214). */
export function LanguageMenu() {
  const { locale, messages: m } = useI18n();
  const [state, action, pending] = useActionState(setPlatformLanguage, { error: false });
  const form = useRef<HTMLFormElement>(null);
  const restoreAfterSubmit = useRef(false);
  const current = options.find((option) => option.value === locale) ?? options[0];

  useEffect(() => {
    const element = form.current?.closest("details");
    if (!element || pending || !restoreAfterSubmit.current) return;
    restoreAfterSubmit.current = false;
    if (state.error) { element.open = true; element.querySelector<HTMLButtonElement>("form button:not(:disabled)")?.focus(); return; }
    element.open = false;
    element.querySelector("summary")?.focus();
  }, [locale, pending, state.error]);

  return <HeaderMenu className="language-menu" label={`${m.platformLanguage}: ${current.label}`} keepOpen={restoreAfterSubmit}
    summary={<><GlobeIcon aria-hidden="true" /><span aria-hidden="true">{current.short}</span></>}>
    <section className="preference-section" aria-label={m.platformLanguage}><h2>{m.platformLanguage}</h2>
      <p className="preference-help">{m.platformLanguageHelp}</p>
      <form ref={form} action={action} onSubmit={() => { restoreAfterSubmit.current = true; }}><fieldset disabled={pending}><legend className="sr-only">{m.platformLanguage}</legend>
        {options.map((option) => <button key={option.value} name="locale" value={option.value} lang={option.value} aria-pressed={locale === option.value} disabled={locale === option.value}>{option.label}</button>)}
      </fieldset></form>
      {pending ? <p role="status">{m.languagePending}</p> : null}
      {state.error ? <p role="alert">{m.languageError}</p> : null}
    </section>
  </HeaderMenu>;
}
