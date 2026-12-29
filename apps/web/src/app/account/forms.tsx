"use client";

import { useActionState, useEffect } from "react";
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

  const errors = { invalid: m.accountInvalid, limited: m.accountLimited, unavailable: m.accountUnavailable };
  const successes = {
    sent: m.accountEmailSent, verified: m.accountVerified, "reset-sent": m.accountResetEmailSent,
    reset: m.accountPasswordReset, changed: m.accountPasswordChanged,
  };
  const feedback = (state: keyof typeof errors | keyof typeof successes | "ready") => {
    if (state === "ready") return null;
    if (state === "invalid" || state === "limited" || state === "unavailable") return <p role="alert">{errors[state]}</p>;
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
      <details className={styles.recovery}>
        <summary>{m.accountForgotPassword}</summary>
        <form className={styles.form} action={requestReset}>
          <label>{m.accountEmail}<input name="email" type="email" autoComplete="email" required maxLength={254} /></label>
          <button className="feed-button" disabled={requestingReset}>{m.accountSendCode}</button>
          {feedback(resetRequest)}
        </form>
        <form className={styles.form} action={completeReset}>
          <label>{m.accountCode}<input name="token" autoComplete="one-time-code" required maxLength={43} /></label>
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
        <label>{m.accountCode}<input name="token" autoComplete="one-time-code" required maxLength={43} /></label>
        <label>{m.accountNewPassword}<input name="password" type="password" autoComplete="new-password" required minLength={12} maxLength={1024} /></label>
        <button className="feed-button" disabled={verifying}>{m.accountVerify}</button>
        {feedback(verification)}
      </form>
    </>}
  </>;
}
