import type { Metadata } from "next";
import { getI18n } from "@/lib/i18n/server";
import { SiteFooter } from "@/components/site-footer";
import { SiteHeader } from "@/components/site-header";
import { ArticleFeed } from "@/components/article-feed";

export async function generateMetadata(): Promise<Metadata> {
  const { messages: m } = await getI18n();
  return { title: `${m.feed} | Acelera News`, description: m.feedDescription };
}

export default async function Feed() {
  const { messages: m } = await getI18n();
  return (
    <div className="site-shell">
      <SiteHeader active="feed" />
      <main id="main-content" className="feed-main">
        <div className="feed-heading">
          <h1 id="feed-title" tabIndex={-1}>{m.publications}</h1>
          <p>{m.feedDescription}</p>
        </div>
        <ArticleFeed />
      </main>
      <SiteFooter surface="feed" />
    </div>
  );
}
