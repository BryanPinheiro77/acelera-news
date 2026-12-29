"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { useI18n } from "./i18n-provider";

// layout "pill" puts the address and the button in one rounded field (landing).
export function NewsletterForm({ action = "subscribe", layout = "card" }: { action?: "subscribe" | "confirm" | "unsubscribe"; layout?: "card" | "pill" }) {
  const { messages: m } = useI18n();
  const token = useRef("");
  const operations = useRef<{ generation: number; controller: AbortController | null }>({ generation: 0, controller: null });
  const [available, setAvailable] = useState(false);
  const [ready, setReady] = useState(false);
  const [credentialValid, setCredentialValid] = useState(action === "subscribe");
  const [state, setState] = useState<"idle" | "pending" | "success" | "failure" | "invalid" | "limited">("idle");
  useEffect(() => {
    const controller = new AbortController();
    const lifecycle = operations.current;
    const readCredential = () => {
      if (action === "subscribe") return;
      lifecycle.generation++;
      lifecycle.controller?.abort();
      lifecycle.controller = null;
      const fragment = new URLSearchParams(window.location.hash.slice(1));
      // Keep the credential only in mounted memory, out of URLs and storage.
      token.current = fragment.get("token") ?? "";
      window.history.replaceState(window.history.state, "", window.location.pathname);
      setCredentialValid(/^[A-Za-z0-9_-]{43}$/.test(token.current));
      setState("idle");
    };
    window.addEventListener("hashchange", readCredential);
    const finish = () => {
      if (controller.signal.aborted) return;
      if (window.location.hash || !token.current) readCredential();
      setReady(true);
    };
    void fetch("/api/newsletter/status", { cache: "no-store", signal: controller.signal }).then(async (response) => {
      const data: unknown = await response.json();
      if (controller.signal.aborted) return;
      setAvailable(response.ok && typeof data === "object" && data !== null && "enabled" in data && data.enabled === true);
      finish();
    }).catch(finish);
    return () => {
      controller.abort();
      lifecycle.generation++;
      lifecycle.controller?.abort();
      lifecycle.controller = null;
      token.current = "";
      window.removeEventListener("hashchange", readCredential);
    };
  }, [action]);

  const canSubmit = ready && credentialValid && (action === "unsubscribe" || available) && state !== "pending" && state !== "success";
  const label = action === "subscribe" ? m.newsletterSubscribe : action === "confirm" ? m.newsletterConfirm : m.newsletterUnsubscribe;
  const pill = layout === "pill" && action === "subscribe";
  return <form className={pill ? "newsletter-form newsletter-form-pill" : "newsletter-form"} onSubmit={async (event) => {
    event.preventDefault();
    const lifecycle = operations.current;
    if (!canSubmit || lifecycle.controller) return;
    const form = event.currentTarget;
    const fields = new FormData(form);
    const operation = lifecycle.generation;
    const credential = token.current;
    const controller = new AbortController();
    lifecycle.controller = controller;
    setState("pending");
    try {
      const response = await fetch(`/api/newsletter/${action}`, {
        method: "POST", headers: { "Content-Type": "application/json" }, cache: "no-store", signal: AbortSignal.any([controller.signal, AbortSignal.timeout(10000)]),
        body: JSON.stringify(action === "subscribe" ? { email: fields.get("email"), consent: fields.get("consent") === "on" } : { token: credential }),
      });
      // Abort cannot undo a remote effect. Only this operation may update its
      // credential's UI; a late result must not consume a newer email link.
      if (operation !== lifecycle.generation || controller.signal.aborted) return;
      if (response.status === 202) { setState("success"); form.reset(); token.current = ""; }
      else setState(response.status === 400 ? "invalid" : response.status === 429 ? "limited" : "failure");
    } catch { if (operation === lifecycle.generation && !controller.signal.aborted) setState("failure"); }
    finally { if (lifecycle.controller === controller) lifecycle.controller = null; }
  }}>
    {pill ? <>
      <label className="sr-only" htmlFor="newsletter-email">{m.newsletterEmail}</label>
      <div className="newsletter-pill">
        <input id="newsletter-email" name="email" type="email" autoComplete="email" placeholder={m.newsletterPlaceholder} required maxLength={254} disabled={!available || state === "pending" || state === "success"} />
        <button className="button button-primary" type="submit" disabled={!canSubmit}>{state === "pending" ? m.newsletterPending : label}</button>
      </div>
      <label className="newsletter-consent"><input name="consent" type="checkbox" required disabled={!available || state === "pending" || state === "success"} /><span>{m.newsletterConsent}</span></label>
    </> : <>
      {action === "subscribe" && <>
        <label htmlFor="newsletter-email">{m.newsletterEmail}</label>
        <input id="newsletter-email" name="email" type="email" autoComplete="email" required maxLength={254} disabled={!available || state === "pending" || state === "success"} />
        <label className="newsletter-consent"><input name="consent" type="checkbox" required disabled={!available || state === "pending" || state === "success"} /><span>{m.newsletterConsent}</span></label>
      </>}
      <button className="button button-primary" type="submit" disabled={!canSubmit}>{state === "pending" ? m.newsletterPending : label}</button>
    </>}
    <p className={state === "success" ? "newsletter-status newsletter-success" : "newsletter-status"} role="status" aria-live="polite">
      {state === "success" && action === "subscribe" ? <><strong>{m.newsletterRequestedTitle}</strong> {m.newsletterRequested}</>
        : state === "success" ? action === "subscribe" ? m.newsletterRequested : action === "confirm" ? m.newsletterConfirmed : m.newsletterCanceled
        : state === "limited" ? m.newsletterLimited
        : state === "invalid" || ready && !credentialValid ? action === "unsubscribe" ? m.newsletterInvalidCancellation : m.newsletterInvalid
        : state === "failure" ? m.newsletterFailure
        : ready && !available && action !== "unsubscribe" ? m.newsletterPreparing : !ready ? m.newsletterPending : ""}
    </p>
    <p className="newsletter-privacy">{m.newsletterPrivacy} <Link href="/privacy">{m.privacyPolicy}</Link></p>
    {action !== "subscribe" && <Link href="/newsletter">{m.newsletterSubscribe}</Link>}
  </form>;
}
