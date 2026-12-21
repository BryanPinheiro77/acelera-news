"use client";

import { useActionState, useEffect } from "react";
import { useI18n } from "@/components/i18n-provider";
import { loginAccount, logoutAccount, refreshAccountSession, registerAccount, verifyAccount } from "./actions";
import styles from "./account.module.css";

export function AccountForms({ email, canRegister, canLogOut }: { email: string | null; canRegister: boolean; canLogOut: boolean }) {
  const { messages: m } = useI18n();
  const [login, signIn, signingIn] = useActionState(loginAccount, "ready");
  const [logout, signOut, signingOut] = useActionState(logoutAccount, "ready");
  const [registration, register, registering] = useActionState(registerAccount, "ready");
  const [verification, verify, verifying] = useActionState(verifyAccount, "ready");

  useEffect(() => {
    if (email) void refreshAccountSession().catch(() => {});
  }, [email]);

  const errors = { invalid: m.accountInvalid, limited: m.accountLimited, unavailable: m.accountUnavailable };
  const feedback = (state: keyof typeof errors | "ready" | "sent" | "verified") => {
    if (state === "ready") return null;
    if (state === "sent") return <p role="status">{m.accountEmailSent}</p>;
    if (state === "verified") return <p role="status">{m.accountVerified}</p>;
    return <p role="alert">{errors[state]}</p>;
  };

  if (canLogOut) return <>
    {email && <p>{email}</p>}
    <form className={styles.form} action={signOut}>
      <button className="feed-button" disabled={signingOut}>{m.signOut}</button>
      {feedback(logout)}
    </form>
  </>;

  return <>
    <form className={styles.form} action={signIn}>
      <label>{m.accountEmail}<input name="email" type="email" autoComplete="username" required maxLength={254} /></label>
      <label>{m.accountPassword}<input name="password" type="password" autoComplete="current-password" required maxLength={1024} /></label>
      <button className="feed-button" disabled={signingIn}>{m.signIn}</button>
      {feedback(login)}
    </form>
    {canRegister && <>
      <form className={styles.form} action={register}>
        <h2>{m.register}</h2>
        <label>{m.accountEmail}<input name="email" type="email" autoComplete="email" required maxLength={254} /></label>
        <button className="feed-button" disabled={registering}>{m.accountSendCode}</button>
        {feedback(registration)}
      </form>
      <form className={styles.form} action={verify}>
        <h2>{m.accountVerify}</h2>
        <label>{m.accountCode}<input name="token" autoComplete="one-time-code" required maxLength={43} /></label>
        <label>{m.accountNewPassword}<input name="password" type="password" autoComplete="new-password" required minLength={15} maxLength={1024} /></label>
        <button className="feed-button" disabled={verifying}>{m.accountVerify}</button>
        {feedback(verification)}
      </form>
    </>}
  </>;
}
