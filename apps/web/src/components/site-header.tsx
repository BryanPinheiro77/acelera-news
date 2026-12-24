"use client";

import Link from "next/link";
import { useI18n } from "./i18n-provider";
import { AccountMenu } from "./account-menu";
import type { ReactNode } from "react";
import { Logo } from "./logo";
import { LanguageMenu } from "./language-menu";
import { ThemeMenu } from "./theme-menu";
import { GitHubLogoIcon } from "@radix-ui/react-icons";

export function SiteHeader({ active, children, className = "" }: { active: "project" | "feed"; children?: ReactNode; className?: string }) {
  const { messages: m } = useI18n();
  return (
    <header className={`site-header${active === "feed" ? " product-header" : ""} ${className}`}>
      <Link className="wordmark" href={active === "feed" ? "/feed" : "/"} aria-label={m.home}><Logo /></Link>
      <div className="header-controls">
        {children ?? (active === "project" ? <nav aria-label={m.mainNav}>
          <a href="#project">{m.project}</a><a href="#reading">{m.reading}</a>
        </nav> : null)}
        <div className="utility-controls">
          {active === "project" && <a className="github-link" href="https://github.com/BryanPinheiro77/acelera-news" target="_blank" rel="noreferrer" aria-label={m.github} title={m.githubTitle}><GitHubLogoIcon aria-hidden="true" /></a>}
          <LanguageMenu />
          <ThemeMenu />
          <AccountMenu />
        </div>
      </div>
    </header>
  );
}
