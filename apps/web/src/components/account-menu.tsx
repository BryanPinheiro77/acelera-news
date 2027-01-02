"use client";

import Link from "next/link";
import { createContext, useContext, type ReactNode } from "react";
import { PersonIcon } from "@radix-ui/react-icons";
import { useI18n } from "./i18n-provider";
import { HeaderMenu } from "./header-menu";

const AccountAccessContext = createContext(false);

export function AccountAccessProvider({ enabled, children }: { enabled: boolean; children: ReactNode }) {
  return <AccountAccessContext value={enabled}>{children}</AccountAccessContext>;
}

/** Until accounts are enabled, the menu says so without taking space (issue #214). */
export function AccountMenu() {
  const accountEnabled = useContext(AccountAccessContext);
  const { messages: m } = useI18n();
  return <HeaderMenu className="account-menu" label={accountEnabled ? m.account : m.accountAccess} summary={<PersonIcon aria-hidden="true" />}>
    <section className="preference-section" aria-label={accountEnabled ? m.account : m.accountAccess}>
      {accountEnabled ? <Link href="/account" className="text-link" prefetch={false}>{m.account}</Link> : <>
        <h2 className="account-menu-heading">{m.account}<span>{m.soon}</span></h2>
        <div className="account-menu-actions"><button type="button" disabled>{m.signIn}</button><button type="button" disabled>{m.register}</button></div>
      </>}
    </section>
  </HeaderMenu>;
}
