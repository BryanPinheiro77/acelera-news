"use client";

import { PersonIcon } from "@radix-ui/react-icons";
import { useI18n } from "./i18n-provider";
import { HeaderMenu } from "./header-menu";

/** Accounts are not available yet; the menu says so without taking space (issue #214). */
export function AccountMenu() {
  const { messages: m } = useI18n();
  return <HeaderMenu className="account-menu" label={m.accountAccess} summary={<PersonIcon aria-hidden="true" />}>
    <section className="preference-section" aria-label={m.accountAccess}>
      <h2 className="account-menu-heading">{m.account}<span>{m.soon}</span></h2>
      <div className="account-menu-actions"><button type="button" disabled>{m.signIn}</button><button type="button" disabled>{m.register}</button></div>
    </section>
  </HeaderMenu>;
}
