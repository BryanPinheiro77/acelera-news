"use client";

import { useState, useSyncExternalStore } from "react";
import { CheckIcon, Link2Icon, Share2Icon } from "@radix-ui/react-icons";
import { shareLinks } from "@/lib/share";
import { useI18n } from "./i18n-provider";

const noSubscription = () => () => {};

export function ShareArticle({ url, title }: { url: string; title: string }) {
  const { messages: m } = useI18n();
  // The system share sheet exists on most phones; the server renders without it.
  const native = useSyncExternalStore(noSubscription, () => typeof navigator.share === "function", () => false);
  const [copied, setCopied] = useState<"done" | "failed" | null>(null);
  async function copy() {
    try {
      await navigator.clipboard.writeText(url);
      setCopied("done");
    } catch {
      setCopied("failed");
    }
  }
  async function share() {
    try {
      await navigator.share({ title, url });
    } catch {
      // Closing the sheet rejects too; there is nothing to report.
    }
  }
  return <div className="reading-share" role="group" aria-label={m.shareArticle}>
    <span>{m.shareArticle}</span>
    {native ? <button type="button" onClick={share}><Share2Icon aria-hidden="true" />{m.shareNative}</button> : null}
    <button type="button" onClick={copy}>{copied === "done" ? <CheckIcon aria-hidden="true" /> : <Link2Icon aria-hidden="true" />}{m.copyLink}</button>
    {shareLinks(url, title).map((link) => <a key={link.name} href={link.href} target="_blank" rel="noopener noreferrer">
      {link.name}<span className="sr-only"> ({m.sourceNewTab})</span></a>)}
    <span className="reading-share-status" role="status">{copied === "done" ? m.linkCopied : copied === "failed" ? m.copyFailed : ""}</span>
  </div>;
}
