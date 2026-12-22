"use client";

import Link from "next/link";
import { createContext, useContext, useActionState, useEffect, useRef, useCallback, type ReactNode } from "react";
import { PersonIcon } from "@radix-ui/react-icons";
import { setPlatformLanguage } from "@/app/actions/language";
import { useI18n } from "./i18n-provider";

const options = [{ value: "pt-BR", label: "Português" }, { value: "en", label: "English" }, { value: "es", label: "Español" }];

const AccountAccessContext = createContext(false);

export function AccountAccessProvider({ enabled, children }: { enabled: boolean; children: ReactNode }) {
  return <AccountAccessContext value={enabled}>{children}</AccountAccessContext>;
}

export function AccountMenu({ children }: { children: ReactNode }) {
  const accountEnabled = useContext(AccountAccessContext);
  const { locale, messages: m } = useI18n();
  const [state, action, pending] = useActionState(setPlatformLanguage, { error: false });
  const details = useRef<HTMLDetailsElement>(null);
  const restoreAfterSubmit = useRef(false);

  const fitPanel = useCallback(() => {
    const element = details.current;
    const panel = element?.querySelector<HTMLElement>(".account-menu-panel");
    if (!element?.open || !panel) return;
    const available = Math.max(0, window.innerHeight - panel.getBoundingClientRect().top - 16);
    panel.style.setProperty("--menu-available-height", `${available}px`);
  }, []);

  useEffect(() => {
    window.addEventListener("resize", fitPanel);
    return () => window.removeEventListener("resize", fitPanel);
  }, [fitPanel]);

  useEffect(() => {
    const element = details.current;
    if (!element || pending || !restoreAfterSubmit.current) return;
    restoreAfterSubmit.current = false;
    if (state.error) { element.open = true; element.querySelector<HTMLButtonElement>("form button:not(:disabled)")?.focus(); return; }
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

  return <details className="account-menu" ref={details} onToggle={fitPanel} onKeyDown={(event) => {
    if (event.key === "Escape" && details.current?.open) {
      details.current.open = false;
      details.current.querySelector("summary")?.focus();
    }
  }}>
    <summary title={m.accountMenu} aria-label={m.accountMenu}><PersonIcon aria-hidden="true" /></summary>
    <div className="account-menu-panel" data-lenis-prevent>
      <section className="preference-section" aria-label={accountEnabled ? m.account : m.accountAccess}>
        {accountEnabled ? <Link href="/account" className="text-link" prefetch={false}>{m.account}</Link> : <>
        <h2 className="account-menu-heading">{m.account}<span>{m.soon}</span></h2>
        <div className="account-menu-actions"><button type="button" disabled>{m.signIn}</button><button type="button" disabled>{m.register}</button></div>
        </>}
      </section>
      <section className="preference-section" aria-label={m.platformLanguage}><h2>{m.platformLanguage}</h2>
      <p className="preference-help">{m.platformLanguageHelp}</p>
      <form action={action} onSubmit={() => { restoreAfterSubmit.current = true; }}><fieldset disabled={pending}><legend className="sr-only">{m.platformLanguage}</legend>
        {options.map((option) => <button key={option.value} name="locale" value={option.value} lang={option.value} aria-pressed={locale === option.value} disabled={locale === option.value}>{option.label}</button>)}
      </fieldset></form>
      {pending ? <p role="status">{m.languagePending}</p> : null}
      {state.error ? <p role="alert">{m.languageError}</p> : null}
      </section>
      <section className="preference-section" aria-label={m.theme}><h2>{m.theme}</h2>{children}</section>
    </div>
  </details>;
}
