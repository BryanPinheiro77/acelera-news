"use client";

import Link from "next/link";
import { useActionState, useEffect, useRef } from "react";
import { useI18n } from "@/components/i18n-provider";
import type { Result } from "@/lib/account-flow";
import { emailCode } from "@/lib/account-link";
import { changePassword, deleteAccount, loginAccount, logoutAccount, refreshAccountSession, registerAccount, requestPasswordReset, resetPassword, verifyAccount } from "./actions";
import styles from "./account.module.css";

function Feedback({ state }: { state: Result }) {
  const { messages: m } = useI18n();
  const errors = { invalid: m.accountInvalid, breached: m.accountPasswordBreached, limited: m.accountLimited, unavailable: m.accountUnavailable };
  const successes = {
    sent: m.accountEmailSent, verified: m.accountVerified, "reset-sent": m.accountResetEmailSent,
    reset: m.accountPasswordReset, changed: m.accountPasswordChanged,
  };
  if (state === "ready") return null;
  if (state === "invalid" || state === "breached" || state === "limited" || state === "unavailable") return <p role="alert">{errors[state]}</p>;
  return <p role="status">{successes[state]}</p>;
}

function Unavailable() {
  const { messages: m } = useI18n();
  return <p role="alert">{m.accountUnavailable}</p>;
}

function SignInLink({ prompt }: { prompt?: string }) {
  const { messages: m } = useI18n();
  return <p className={styles.switch}>{prompt ?? m.accountHaveAccount} <Link href="/account/sign-in" prefetch={false}>{m.signIn}</Link></p>;
}

export function SignInForm({ emailFlows }: { emailFlows: boolean }) {
  const { messages: m } = useI18n();
  const [login, signIn, signingIn] = useActionState(loginAccount, "ready");
  return <>
    <form className={styles.form} action={signIn}>
      <label>{m.accountEmail}<input name="email" type="email" autoComplete="username" required maxLength={254} /></label>
      <label>{m.accountPassword}<input name="password" type="password" autoComplete="current-password" required maxLength={1024} /></label>
      {emailFlows && <Link className={styles.aside} href="/account/forgot-password" prefetch={false}>{m.accountForgotPassword}</Link>}
      <button className="feed-button" disabled={signingIn}>{m.signIn}</button>
      <Feedback state={login} />
    </form>
    {emailFlows && <p className={styles.switch}>{m.accountNoAccount} <Link href="/account/register" prefetch={false}>{m.register}</Link></p>}
  </>;
}

export function RegisterForm({ emailFlows }: { emailFlows: boolean }) {
  const { messages: m } = useI18n();
  const [registration, register, registering] = useActionState(registerAccount, "ready");
  return <>
    {emailFlows ? <form className={styles.form} action={register}>
      <p>{m.accountRegisterHelp}</p>
      <label>{m.accountEmail}<input name="email" type="email" autoComplete="email" required maxLength={254} /></label>
      <button className="feed-button" disabled={registering}>{m.accountSendLink}</button>
      <Feedback state={registration} />
    </form> : <Unavailable />}
    <SignInLink />
  </>;
}

export function ForgotPasswordForm({ emailFlows }: { emailFlows: boolean }) {
  const { messages: m } = useI18n();
  const [request, requestReset, requesting] = useActionState(requestPasswordReset, "ready");
  return <>
    {emailFlows ? <form className={styles.form} action={requestReset}>
      <p>{m.accountForgotHelp}</p>
      <label>{m.accountEmail}<input name="email" type="email" autoComplete="email" required maxLength={254} /></label>
      <button className="feed-button" disabled={requesting}>{m.accountSendLink}</button>
      <Feedback state={request} />
    </form> : <Unavailable />}
    <SignInLink prompt={m.accountRememberedPassword} />
  </>;
}

/**
 * Email links carry the code in the fragment (#verify=… or #reset=…), which
 * never reaches the server. With it, the code goes into a hidden input, whose
 * value survives the form reset after a failed attempt, and the paste field is
 * disabled and hidden; without it, the reader pastes the code from the email.
 */
function CodeField({ kind }: { kind: "verify" | "reset" }) {
  const { messages: m } = useI18n();
  const fromLink = useRef<HTMLInputElement>(null);
  const pasted = useRef<HTMLInputElement>(null);
  const note = useRef<HTMLParagraphElement>(null);
  useEffect(() => {
    const found = emailCode(window.location.hash);
    if (found?.kind !== kind || !fromLink.current || !pasted.current || !note.current) return;
    history.replaceState(null, "", window.location.pathname + window.location.search);
    fromLink.current.value = found.code;
    fromLink.current.disabled = false;
    pasted.current.disabled = true;
    pasted.current.parentElement!.hidden = true;
    note.current.hidden = false;
    pasted.current.form?.querySelector<HTMLInputElement>('input[name="password"]')?.focus();
  }, [kind]);
  return <>
    <input ref={fromLink} type="hidden" name="token" disabled />
    <p ref={note} className={styles.aside} hidden>{m.accountCodeFromLink}</p>
    <label>{m.accountCode}<input ref={pasted} name="token" autoComplete="one-time-code" required minLength={43} maxLength={43} /></label>
  </>;
}

export function ConfirmForm() {
  const { messages: m } = useI18n();
  const [verification, verify, verifying] = useActionState(verifyAccount, "ready");
  return <>
    <form className={styles.form} action={verify}>
      <CodeField kind="verify" />
      <label>{m.accountNewPassword}<input name="password" type="password" autoComplete="new-password" required minLength={12} maxLength={1024} /></label>
      <button className="feed-button" disabled={verifying}>{m.register}</button>
      <Feedback state={verification} />
    </form>
    <SignInLink />
  </>;
}

export function ResetPasswordForm() {
  const { messages: m } = useI18n();
  const [reset, completeReset, resetting] = useActionState(resetPassword, "ready");
  return <>
    <form className={styles.form} action={completeReset}>
      <CodeField kind="reset" />
      <label>{m.accountNewPassword}<input name="password" type="password" autoComplete="new-password" required minLength={12} maxLength={1024} /></label>
      <button className="feed-button" disabled={resetting}>{m.accountResetPassword}</button>
      <Feedback state={reset} />
    </form>
    <SignInLink prompt={m.accountRememberedPassword} />
  </>;
}

export function AccountSettings({ email, newsletterErasure }: { email: string | null; newsletterErasure: boolean }) {
  const { messages: m } = useI18n();
  const [logout, signOut, signingOut] = useActionState(logoutAccount, "ready");
  const [change, submitChange, changing] = useActionState(changePassword, "ready");
  const [deletion, submitDeletion, deleting] = useActionState(deleteAccount, "ready");

  useEffect(() => {
    if (email) void refreshAccountSession().catch(() => {});
  }, [email]);

  return <>
    {email && <>
      <p>{email}</p>
      <form className={styles.form} action={submitChange}>
        <h2>{m.accountChangePassword}</h2>
        <label>{m.accountCurrentPassword}<input name="currentPassword" type="password" autoComplete="current-password" required maxLength={1024} /></label>
        <label>{m.accountNewPassword}<input name="password" type="password" autoComplete="new-password" required minLength={12} maxLength={1024} /></label>
        <button className="feed-button" disabled={changing}>{m.accountChangePassword}</button>
        <Feedback state={change} />
      </form>
    </>}
    <form className={styles.form} action={signOut}>
      <button className="feed-button" disabled={signingOut}>{m.signOut}</button>
      <Feedback state={logout} />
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
      <Feedback state={deletion} />
    </form>}
  </>;
}
