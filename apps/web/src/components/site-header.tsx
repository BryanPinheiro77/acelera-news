import Link from "next/link";
import type { ReactNode } from "react";
import { Logo } from "./logo";
import { ThemeControl } from "./theme-control";
import { GitHubLogoIcon } from "@radix-ui/react-icons";

export function SiteHeader({ active, children }: { active: "project" | "feed"; children?: ReactNode }) {
  return (
    <header className={`site-header${active === "feed" ? " product-header" : ""}`}>
      <Link className="wordmark" href={active === "feed" ? "/feed" : "/"} aria-label="Acelera News, início"><Logo /></Link>
      <div className="header-controls">
        {children ?? <nav aria-label="Navegação principal">
          {active === "project" ? (
            <><a href="#project">O projeto</a><a href="#reading">A leitura</a></>
          ) : (
            <Link href="/feed" aria-current="page">Feed</Link>
          )}
        </nav>}
        <div className="utility-controls">
          {active === "project" && <a className="github-link" href="https://github.com/BryanPinheiro77/acelera-news" target="_blank" rel="noreferrer" aria-label="Acelera News no GitHub (abre em nova aba)" title="Código no GitHub"><GitHubLogoIcon aria-hidden="true" /></a>}
          {active === "feed" ? <div className="account-actions" aria-label="Acesso à conta, em breve"><button disabled>Entrar <small>Em breve</small></button><button disabled>Criar conta <small>Em breve</small></button></div> : null}
          <ThemeControl />
        </div>
      </div>
    </header>
  );
}
