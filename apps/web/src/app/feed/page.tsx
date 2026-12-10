import type { Metadata } from "next";
import { SiteFooter } from "@/components/site-footer";
import { SiteHeader } from "@/components/site-header";
import { ArticleFeed } from "@/components/article-feed";

export const metadata: Metadata = {
  title: "Feed | Acelera News",
  description: "O espaço de leitura do Acelera News. Notícias e pesquisas do Brasil e do mundo, conectadas à fonte.",
};

export default function Feed() {
  return (
    <div className="site-shell">
      <SiteHeader active="feed" />
      <main id="main-content" className="feed-main">
        <div className="feed-heading">
          <h1 id="feed-title" tabIndex={-1}>Publicações</h1>
          <p>Tecnologia do Brasil e do mundo, com acesso à fonte original.</p>
        </div>
        <ArticleFeed />
      </main>
      <SiteFooter surface="feed" />
    </div>
  );
}
