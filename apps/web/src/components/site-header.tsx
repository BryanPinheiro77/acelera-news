"use client";

import Link from "next/link";
import { useI18n } from "./i18n-provider";
import { LanguageControl } from "./language-control";
import type { ReactNode } from "react";
import { Logo } from "./logo";
import { ThemeControl } from "./theme-control";
import { GitHubLogoIcon } from "@radix-ui/react-icons";

export function SiteHeader({ active, children, className = "" }: { active: "project" | "feed"; children?: ReactNode; className?: string }) {
  const { messages: m } = useI18n();
  return (
    <header className={`site-header${active === "feed" ? " product-header" : ""} ${className}`}>
      <Link className="wordmark" href={active === "feed" ? "/feed" : "/"} aria-label={m.home}><Logo /></Link>
      <div className="header-controls">
        {children ?? <nav aria-label={m.mainNav}>
          {active === "project" ? (
            <><a href="#project">{m.project}</a><a href="#reading">{m.reading}</a></>
          ) : (
            <Link href="/feed" aria-current="page">{m.feed}</Link>
          )}
        </nav>}
        <div className="utility-controls">
          {active === "project" && <a className="github-link" href="https://github.com/BryanPinheiro77/acelera-news" target="_blank" rel="noreferrer" aria-label={m.github} title={m.githubTitle}><GitHubLogoIcon aria-hidden="true" /></a>}
          <LanguageControl />
          <ThemeControl />
          {active === "feed" ? <div className="account-actions" aria-label={m.accountAccess}><button disabled>{m.signIn} <small>{m.soon}</small></button><button disabled>{m.register} <small>{m.soon}</small></button></div> : null}
        </div>
      </div>
    </header>
  );
}
