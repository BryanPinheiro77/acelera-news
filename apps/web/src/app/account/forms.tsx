"use client";

import { useActionState, useEffect, useRef } from "react";
import { useI18n } from "@/components/i18n-provider";
import { changePassword, deleteAccount, loginAccount, logoutAccount, refreshAccountSession, registerAccount, requestPasswordReset, resetPassword, verifyAccount } from "./actions";
import styles from "./account.module.css";

export function AccountForms({ email, canUseEmailFlows, canLogOut, newsletterErasure }: {
  email: string | null; canUseEmailFlows: boolean; canLogOut: boolean; newsletterErasure: boolean;
}) {
  const { messages: m } = useI18n();
  const [login, signIn, signingIn] = useActionState(loginAccount, "ready");
  const [logout, signOut, signingOut] = useActionState(logoutAccount, "ready");
  const [registration, register, registering] = useActionState(registerAccount, "ready");
  const [verification, verify, verifying] = useActionState(verifyAccount, "ready");

  const [resetRequest, requestReset, requestingReset] = useActionState(requestPasswordReset, "ready");
  const [reset, completeReset, resetting] = useActionState(resetPassword, "ready");
  const [change, submitChange, changing] = useActionState(changePassword, "ready");
  const [deletion, submitDeletion, deleting] = useActionState(deleteAccount, "ready");

  useEffect(() => {
    if (email) void refreshAccountSession().catch(() => {});
  }, [email]);

  // Email links carry the code in the fragment (#verify=… or #reset=…), which
  // never reaches the server. Fill the matching field, then drop the fragment.
  // The effect runs again when the signed-in state changes.
  const verifyCode = useRef<HTMLInputElement>(null);
  const resetCode = useRef<HTMLInputElement>(null);
  const recovery = useRef<HTMLDetailsElement>(null);
  useEffect(() => {
    const match = /^#(verify|reset)=([A-Za-z0-9_-]{43})$/.exec(window.location.hash);
    const input = match?.[1] === "reset" ? resetCode.current : verifyCode.current;
    // Signed in, or with email flows unavailable, the form is not rendered:
    // keep the fragment so the code is still there after signing out.
    if (!match || !input) return;
    history.replaceState(null, "", window.location.pathname + window.location.search);
    if (match[1] === "reset" && recovery.current) recovery.current.open = true;
    input.value = match[2];
    input.form?.querySelector<HTMLInputElement>('input[name="password"]')?.focus();
  }, [canLogOut, canUseEmailFlows]);

  const errors = { invalid: m.accountInvalid, breached: m.accountPasswordBreached, limited: m.accountLimited, unavailable: m.accountUnavailable };
  const successes = {
    sent: m.accountEmailSent, verified: m.accountVerified, "reset-sent": m.accountResetEmailSent,
    reset: m.accountPasswordReset, changed: m.accountPasswordChanged,
  };
  const feedback = (state: keyof typeof errors | keyof typeof successes | "ready") => {
    if (state === "ready") return null;
    if (state === "invalid" || state === "breached" || state === "limited" || state === "unavailable") return <p role="alert">{errors[state]}</p>;
    return <p role="status">{successes[state]}</p>;
  };

  if (canLogOut) return <>
    {email && <>
      <p>{email}</p>
      <form className={styles.form} action={submitChange}>
        <h2>{m.accountChangePassword}</h2>
        <label>{m.accountCurrentPassword}<input name="currentPassword" type="password" autoComplete="current-password" required maxLength={1024} /></label>
        <label>{m.accountNewPassword}<input name="password" type="password" autoComplete="new-password" required minLength={12} maxLength={1024} /></label>
        <button className="feed-button" disabled={changing}>{m.accountChangePassword}</button>
        {feedback(change)}
      </form>
    </>}
    <form className={styles.form} action={signOut}>
      <button className="feed-button" disabled={signingOut}>{m.signOut}</button>
      {feedback(logout)}
    </form>
    {email && <form className={styles.form} action={submitDeletion}>
      <h2>{m.accountDelete}</h2>
      <p>{m.accountDeleteHelp}</p>
      <label>{m.accountCurrentPassword}<input name="currentPassword" type="password" autoComplete="current-password" required maxLength={1024} /></label>
      {newsletterErasure && <fieldset className={styles.choice}>
        <legend>{m.accountDeleteNewsletter}</legend>
        <label><input type="radio" name="newsletter" value="keep" defaultChecked />{m.accountDeleteNewsletterKeep}</label>
        <label><input type="radio" name="newsletter" value="unsubscribe" />{m.accountDeleteNewsletterCancel}</label>
      </fieldset>}
      <label className={styles.confirm}><input type="checkbox" name="confirm" value="yes" required />{m.accountDeleteConfirm}</label>
      <button className="feed-button" disabled={deleting}>{m.accountDelete}</button>
      {feedback(deletion)}
    </form>}
  </>;

  return <>
    <form className={styles.form} action={signIn}>
      <label>{m.accountEmail}<input name="email" type="email" autoComplete="username" required maxLength={254} /></label>
      <label>{m.accountPassword}<input name="password" type="password" autoComplete="current-password" required maxLength={1024} /></label>
      <button className="feed-button" disabled={signingIn}>{m.signIn}</button>
      {feedback(login)}
    </form>
    {canUseEmailFlows && <>
      <details ref={recovery} className={styles.recovery}>
        <summary>{m.accountForgotPassword}</summary>
        <form className={styles.form} action={requestReset}>
          <label>{m.accountEmail}<input name="email" type="email" autoComplete="email" required maxLength={254} /></label>
          <button className="feed-button" disabled={requestingReset}>{m.accountSendCode}</button>
          {feedback(resetRequest)}
        </form>
        <form className={styles.form} action={completeReset}>
          <label>{m.accountCode}<input ref={resetCode} name="token" autoComplete="one-time-code" required maxLength={43} /></label>
          <label>{m.accountNewPassword}<input name="password" type="password" autoComplete="new-password" required minLength={12} maxLength={1024} /></label>
          <button className="feed-button" disabled={resetting}>{m.accountResetPassword}</button>
          {feedback(reset)}
        </form>
      </details>
      <form className={styles.form} action={register}>
        <h2>{m.register}</h2>
        <label>{m.accountEmail}<input name="email" type="email" autoComplete="email" required maxLength={254} /></label>
        <button className="feed-button" disabled={registering}>{m.accountSendCode}</button>
        {feedback(registration)}
      </form>
      <form className={styles.form} action={verify}>
        <h2>{m.accountVerify}</h2>
        <label>{m.accountCode}<input ref={verifyCode} name="token" autoComplete="one-time-code" required maxLength={43} /></label>
        <label>{m.accountNewPassword}<input name="password" type="password" autoComplete="new-password" required minLength={12} maxLength={1024} /></label>
        <button className="feed-button" disabled={verifying}>{m.accountVerify}</button>
        {feedback(verification)}
      </form>
    </>}
  </>;
}
