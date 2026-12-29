import { notFound } from "next/navigation";
import { ArticleReader } from "@/components/article-reader";
import { SiteHeader } from "@/components/site-header";
import { SiteFooter } from "@/components/site-footer";
import { headers } from "next/headers";
import type { Metadata, ResolvingMetadata } from "next";
import { getI18n } from "@/lib/i18n/server";
import { readingMetadata } from "@/lib/article-upstream";

// Each publication names itself in tabs and link previews. Reading pages stay
// out of search indexes, as before. The page's openGraph replaces the inherited
// one, so it extends the layout's site name, locale and shared image.
export async function generateMetadata({ params }: { params: Promise<{ id: string }> }, parent: ResolvingMetadata): Promise<Metadata> {
  const [{ id }, { locale, messages: m }, requestHeaders] = await Promise.all([params, getI18n(), headers()]);
  const robots = { index: false, follow: false };
  const own = await readingMetadata(process.env.API_ORIGIN ?? "http://127.0.0.1:8080", id, locale, { headers: requestHeaders });
  if (!own) return { title: `${m.articleReading}: Acelera News`, robots };
  const title = `${own.title} | Acelera News`;
  return {
    title, description: own.description || undefined, robots,
    alternates: { canonical: `/articles/${id}` },
    openGraph: { ...(await parent).openGraph, title: own.title, description: own.description || undefined, type: "article", url: `/articles/${id}` },
  };
}

export default async function ReadingPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  if (!/^[1-9]\d{0,15}$/.test(id) || !Number.isSafeInteger(Number(id))) notFound();
  return <div className="site-shell"><SiteHeader active="feed" /><main id="main-content" className="reading-main"><ArticleReader id={Number(id)} shareURL={new URL(`/articles/${id}`, process.env.SITE_URL ?? "http://127.0.0.1:3000").href} /></main><SiteFooter surface="feed" /></div>;
}
